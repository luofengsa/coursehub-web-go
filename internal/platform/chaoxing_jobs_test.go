package platform

import "testing"

func TestChaoxingJobsSetting(t *testing.T) {
	cx := &Chaoxing{}
	if got := cx.chapterJobs(); got != 5 {
		t.Fatalf("未注入设置时应保留旧兜底 5，实际 %d", got)
	}
	cx.SetJobs(8)
	if got := cx.chapterJobs(); got != 8 {
		t.Fatalf("chapterJobs = %d, want 8", got)
	}
	cx.SetJobs(0)
	if got := cx.chapterJobs(); got != 1 {
		t.Fatalf("非法线程数应钳制为 1，实际 %d", got)
	}
}

func TestChaoxingJobsAndSpeedProvidersApplyLive(t *testing.T) {
	cx := &Chaoxing{}
	jobs, speed := 3, 1.0
	cx.SetJobsProvider(func() int { return jobs })
	cx.SetSpeedProvider(func() float64 { return speed })
	if cx.chapterJobs() != 3 || cx.currentSpeed() != 1 {
		t.Fatalf("initial jobs=%d speed=%v", cx.chapterJobs(), cx.currentSpeed())
	}
	jobs, speed = 7, 1.5
	if cx.chapterJobs() != 7 || cx.currentSpeed() != 1.5 {
		t.Fatalf("live update not seen: jobs=%d speed=%v", cx.chapterJobs(), cx.currentSpeed())
	}
}
