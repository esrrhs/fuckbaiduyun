package job

import "sync/atomic"

// Progress 记录任务与当前文件的进度，可并发读取。
type Progress struct {
	jobsTotal   atomic.Int32
	jobsDone    atomic.Int32
	fileTotal   atomic.Int64
	fileDone    atomic.Int64
	currentFile atomic.Value // string
}

// Jobs 返回已完成任务数和任务总数。
func (p *Progress) Jobs() (done, total int32) {
	return p.jobsDone.Load(), p.jobsTotal.Load()
}

// File 返回当前文件已处理字节和总字节。
func (p *Progress) File() (done, total int64) {
	return p.fileDone.Load(), p.fileTotal.Load()
}

// CurrentFile 返回正在处理的文件路径（可能为空）。
func (p *Progress) CurrentFile() string {
	if p == nil {
		return ""
	}
	v := p.currentFile.Load()
	if v == nil {
		return ""
	}
	s, _ := v.(string)
	return s
}

func (p *Progress) setCurrentFile(name string) {
	if p == nil {
		return
	}
	p.currentFile.Store(name)
}
