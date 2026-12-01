package app

import "github.com/egoist/mygo"

type configJob struct {
	ready    chan struct{}
	complete func()
}

func (a *Application) onMain(fn func()) {
	if a.dispatch != nil {
		a.dispatch(fn)
	} else {
		mygo.RunOnMain(fn)
	}
}

func (a *Application) runConfigJob(work, complete func()) {
	job := &configJob{ready: make(chan struct{}), complete: complete}
	a.configJobs = append(a.configJobs, job)
	go func() {
		a.persistMu.Lock()
		work()
		a.persistMu.Unlock()
		close(job.ready)
		a.onMain(func() { a.finishConfigJob(job) })
	}()
}

func (a *Application) finishConfigJob(job *configJob) {
	if job.complete == nil {
		return
	}
	<-job.ready
	complete := job.complete
	job.complete = nil
	for i, pending := range a.configJobs {
		if pending == job {
			copy(a.configJobs[i:], a.configJobs[i+1:])
			a.configJobs[len(a.configJobs)-1] = nil
			a.configJobs = a.configJobs[:len(a.configJobs)-1]
			break
		}
	}
	complete()
	a.redraw()
}

func (a *Application) finishConfigJobs() {
	for len(a.configJobs) != 0 {
		a.finishConfigJob(a.configJobs[0])
	}
}
