package platform

import (
	"context"
	"image"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	winRT         = windows.NewLazySystemDLL("combase.dll")
	createHString = winRT.NewProc("WindowsCreateString")
	deleteHString = winRT.NewProc("WindowsDeleteString")
	rawHString    = winRT.NewProc("WindowsGetStringRawBuffer")
)

func ocrHString(text string) uintptr {
	value := syscall.StringToUTF16(text)
	var h uintptr
	if hr, _, _ := createHString.Call(uintptr(unsafe.Pointer(&value[0])), uintptr(len(value)-1), uintptr(unsafe.Pointer(&h))); !ok(hr) {
		return 0
	}
	return h
}

func ocrFactory(class, iid string) uintptr {
	name := ocrHString(class)
	if name == 0 {
		return 0
	}
	defer deleteHString.Call(name)
	id, err := windows.GUIDFromString(iid)
	if err != nil {
		return 0
	}
	var factory uintptr
	if hr, _, _ := winRT.NewProc("RoGetActivationFactory").Call(name, uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&factory))); !ok(hr) {
		return 0
	}
	return factory
}

//go:uintptrescapes
func ocrCall(object uintptr, slot int, args ...uintptr) uintptr {
	return comCall(object, slot, args...)
}

func (windowsRegionOCR) Recognize(ctx context.Context, crop *OCRBitmap) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if hr, _, _ := winRT.NewProc("RoInitialize").Call(1); !ok(hr) {
		return nil, ErrOCRRead
	}
	defer winRT.NewProc("RoUninitialize").Call()

	engines := ocrFactory("Windows.Media.Ocr.OcrEngine", "{5BFFA85A-3384-3540-9940-699120D428A8}")
	if engines == 0 {
		return nil, ErrOCRRead
	}
	defer release(engines)
	var limit uint32
	if !ok(ocrCall(engines, 6, uintptr(unsafe.Pointer(&limit)))) || limit == 0 {
		return nil, ErrOCRRead
	}

	crop = fitOCRBitmap(crop, int(limit))
	bitmap := ocrSoftwareBitmap(crop)
	if bitmap == 0 {
		return nil, ErrOCRRead
	}
	defer release(bitmap)

	if area := crop.Width * crop.Height; area >= 300_000 && area <= 2_000_000 {
		return recognizeOCRWithOverlap(ctx, engines, bitmap, crop)
	}
	return recognizeBilingual(ctx, func(chinese bool) ([]string, error) {
		return recognizeOCRLanguage(ctx, engines, bitmap, crop, chinese)
	})
}

func recognizeOCRWithOverlap(ctx context.Context, engines, bitmap uintptr, crop *OCRBitmap) ([]string, error) {
	first, firstErr := startOCRRecognition(ctx, engines, bitmap, true)
	defer first.close()
	var second ocrRecognition
	if firstErr == nil {

		if separate := ocrSoftwareBitmap(crop); separate != 0 {
			defer release(separate)
			second, _ = startOCRRecognition(ctx, engines, separate, false)
		}
	}
	defer func() {
		if second.operation != 0 {
			cancelOCRRecognition(second.operation)
			second.close()
		}
	}()
	return recognizeBilingual(ctx, func(chinese bool) ([]string, error) {
		if chinese {
			if firstErr != nil {
				return nil, firstErr
			}
			return readOCRRecognition(ctx, first.operation, crop)
		}
		if second.operation == 0 {
			return recognizeOCRLanguage(ctx, engines, bitmap, crop, false)
		}
		run := second
		second = ocrRecognition{}
		defer run.close()
		lines, err := readOCRRecognition(ctx, run.operation, nil)
		if err != nil && ctx.Err() == nil {
			return recognizeOCRLanguage(ctx, engines, bitmap, crop, false)
		}
		return lines, err
	})
}

func recognizeOCRLanguage(ctx context.Context, engines, bitmap uintptr, crop *OCRBitmap, chinese bool) ([]string, error) {
	run, err := startOCRRecognition(ctx, engines, bitmap, chinese)
	if err != nil {
		return nil, err
	}
	defer run.close()
	if !chinese {
		crop = nil
	}
	return readOCRRecognition(ctx, run.operation, crop)
}

type ocrRecognition struct{ operation, engine uintptr }

func (r ocrRecognition) close() {
	release(r.operation)
	release(r.engine)
}

func startOCRRecognition(ctx context.Context, engines, bitmap uintptr, chinese bool) (ocrRecognition, error) {
	if err := ctx.Err(); err != nil {
		return ocrRecognition{}, err
	}
	engine, err := installedOCREngine(engines, chinese)
	if err != nil {
		return ocrRecognition{}, err
	}
	var operation uintptr
	if !ok(ocrCall(engine, 6, bitmap, uintptr(unsafe.Pointer(&operation)))) || operation == 0 {
		release(engine)
		return ocrRecognition{}, ErrOCRRead
	}
	return ocrRecognition{operation: operation, engine: engine}, nil
}

func readOCRRecognition(ctx context.Context, operation uintptr, crop *OCRBitmap) ([]string, error) {
	result, err := ocrAwait(ctx, operation)
	if err != nil {
		return nil, err
	}
	defer release(result)
	return ocrLines(ctx, result, crop)
}

const asyncInfoIID = "{00000036-0000-0000-C000-000000000046}"

func cancelOCRRecognition(operation uintptr) {
	if info := ocrInterface(operation, asyncInfoIID); info != 0 {
		ocrCall(info, 9)
		release(info)
	}
}

func installedOCREngine(engines uintptr, chinese bool) (uintptr, error) {
	var languages uintptr
	if !ok(ocrCall(engines, 7, uintptr(unsafe.Pointer(&languages)))) || languages == 0 {
		return 0, ErrOCRRead
	}
	defer release(languages)
	var count uint32
	if !ok(ocrCall(languages, 7, uintptr(unsafe.Pointer(&count)))) {
		return 0, ErrOCRRead
	}
	for i := uint32(0); i < count; i++ {
		engine, err := tryOCRLanguage(engines, languages, i, chinese)
		if err != nil || engine != 0 {
			return engine, err
		}
	}
	return 0, ErrOCRLanguage
}

func tryOCRLanguage(engines, languages uintptr, index uint32, chinese bool) (uintptr, error) {
	var language, tag uintptr
	if !ok(ocrCall(languages, 6, uintptr(index), uintptr(unsafe.Pointer(&language)))) || language == 0 {
		return 0, ErrOCRRead
	}
	defer release(language)
	if !ok(ocrCall(language, 6, uintptr(unsafe.Pointer(&tag)))) {
		return 0, ErrOCRRead
	}
	languageTag := strings.ToLower(readOCRString(tag))
	deleteHString.Call(tag)
	primary, _, _ := strings.Cut(languageTag, "-")
	matches := primary == "en"
	if chinese {
		matches = languageTag == "zh-hans" || strings.HasPrefix(languageTag, "zh-hans-") || languageTag == "zh-cn"
	}
	if !matches {
		return 0, nil
	}
	var engine uintptr
	if !ok(ocrCall(engines, 9, language, uintptr(unsafe.Pointer(&engine)))) {
		return 0, ErrOCRRead
	}
	return engine, nil
}

func ocrInterface(object uintptr, iid string) uintptr {
	id, err := windows.GUIDFromString(iid)
	if err != nil {
		return 0
	}
	var iface uintptr
	if !ok(ocrCall(object, 0, uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&iface)))) {
		return 0
	}
	return iface
}

func ocrSoftwareBitmap(crop *OCRBitmap) uintptr {
	buffers := ocrFactory("Windows.Storage.Streams.Buffer", "{71AF914D-C10F-484B-BC50-14BC623B3A27}")
	defer release(buffers)
	bitmaps := ocrFactory("Windows.Graphics.Imaging.SoftwareBitmap", "{DF0385DB-672F-4A9D-806E-C2442F343E86}")
	defer release(bitmaps)
	var buffer uintptr
	if !ok(ocrCall(buffers, 6, uintptr(len(crop.Pixels)), uintptr(unsafe.Pointer(&buffer)))) || buffer == 0 {
		return 0
	}
	defer release(buffer)
	access := ocrInterface(buffer, "{905A0FEF-BC53-11DF-8C49-001E4FC686DA}")
	defer release(access)
	var data unsafe.Pointer
	if !ok(ocrCall(access, 3, uintptr(unsafe.Pointer(&data)))) || data == nil {
		return 0
	}
	copy(unsafe.Slice((*byte)(data), len(crop.Pixels)), crop.Pixels)
	if !ok(ocrCall(buffer, 8, uintptr(len(crop.Pixels)))) {
		return 0
	}
	var bitmap uintptr
	if !ok(ocrCall(bitmaps, 10, buffer, 87, uintptr(crop.Width), uintptr(crop.Height), 2, uintptr(unsafe.Pointer(&bitmap)))) {
		return 0
	}
	return bitmap
}

func fitOCRBitmap(b *OCRBitmap, limit int) *OCRBitmap {
	largest := max(b.Width, b.Height)
	if largest <= limit {
		return b
	}
	w, h := max(1, b.Width*limit/largest), max(1, b.Height*limit/largest)
	scaled := &OCRBitmap{Pixels: make([]byte, w*h*4), Width: w, Height: h}
	for y := range h {
		for x := range w {
			from := (y*b.Height/h*b.Width + x*b.Width/w) * 4
			to := (y*w + x) * 4
			copy(scaled.Pixels[to:to+4], b.Pixels[from:from+4])
		}
	}
	return scaled
}

func ocrAwait(ctx context.Context, operation uintptr) (uintptr, error) {
	info := ocrInterface(operation, asyncInfoIID)
	if info == 0 {
		return 0, ErrOCRRead
	}
	defer release(info)
	tick := time.NewTicker(15 * time.Millisecond)
	defer tick.Stop()
	for {
		var status int32
		if !ok(ocrCall(info, 7, uintptr(unsafe.Pointer(&status)))) {
			return 0, ErrOCRRead
		}
		switch status {
		case 0:
		case 1:
			defer ocrCall(info, 10)
			var result uintptr
			if ok(ocrCall(operation, 8, uintptr(unsafe.Pointer(&result)))) && result != 0 {
				return result, nil
			}
			return 0, ErrOCRRead
		default:
			ocrCall(info, 10)
			return 0, ErrOCRRead
		}
		select {
		case <-ctx.Done():
			ocrCall(info, 9)
			return 0, ctx.Err()
		case <-tick.C:
		}
	}
}

func ocrLines(ctx context.Context, result uintptr, crop *OCRBitmap) ([]string, error) {
	var lines uintptr
	if !ok(ocrCall(result, 6, uintptr(unsafe.Pointer(&lines)))) || lines == 0 {
		return nil, ErrOCRRead
	}
	defer release(lines)
	var size uint32
	if !ok(ocrCall(lines, 7, uintptr(unsafe.Pointer(&size)))) {
		return nil, ErrOCRRead
	}
	text := make([]string, 0, size)
	for i := uint32(0); i < size; i++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		line, err := ocrLine(lines, i, crop)
		if err != nil {
			return nil, err
		}
		text = append(text, line)
	}
	return text, nil
}

func ocrLine(lines uintptr, index uint32, crop *OCRBitmap) (string, error) {
	var line, value uintptr
	if !ok(ocrCall(lines, 6, uintptr(index), uintptr(unsafe.Pointer(&line)))) || line == 0 {
		return "", ErrOCRRead
	}
	defer release(line)
	if !ok(ocrCall(line, 7, uintptr(unsafe.Pointer(&value)))) {
		return "", ErrOCRRead
	}
	defer deleteHString.Call(value)
	text := readOCRString(value)
	if crop != nil && mixedOCRStopCandidate(text) && hasOCRStopShape(crop, ocrLastWordBounds(line)) {
		text = strings.TrimSuffix(text, "o") + "。"
	}
	return text, nil
}

func ocrLastWordBounds(line uintptr) image.Rectangle {
	var words, word uintptr
	if !ok(ocrCall(line, 6, uintptr(unsafe.Pointer(&words)))) || words == 0 {
		return image.Rectangle{}
	}
	defer release(words)
	var count uint32
	if !ok(ocrCall(words, 7, uintptr(unsafe.Pointer(&count)))) || count == 0 ||
		!ok(ocrCall(words, 6, uintptr(count-1), uintptr(unsafe.Pointer(&word)))) || word == 0 {
		return image.Rectangle{}
	}
	defer release(word)
	var rect struct{ X, Y, Width, Height float32 }
	if !ok(ocrCall(word, 6, uintptr(unsafe.Pointer(&rect)))) || rect.Width <= 0 || rect.Height <= 0 {
		return image.Rectangle{}
	}
	return image.Rect(int(rect.X), int(rect.Y), int(rect.X+rect.Width+0.999), int(rect.Y+rect.Height+0.999))
}

func readOCRString(value uintptr) string {
	var length uint32
	data, _, _ := rawHString.Call(value, uintptr(unsafe.Pointer(&length)))
	if length == 0 || data == 0 {
		return ""
	}
	return windows.UTF16ToString(unsafe.Slice((*uint16)(nativePointer(data)), length))
}
