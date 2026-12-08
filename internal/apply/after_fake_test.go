package apply

import "time"

// delayRecorder は、待つよう求められた時間を記録し、実時間を待たずに経過を知らせる。
type delayRecorder struct {
	delays []time.Duration
}

func (r *delayRecorder) after(d time.Duration) <-chan time.Time {
	r.delays = append(r.delays, d)
	elapsed := make(chan time.Time, 1)
	elapsed <- time.Time{}
	return elapsed
}

// reobservationDelays は、execution が反映の遅れを待って観測し直す前に待つ時間を、観測し直す順に並べたもの。
// テストが使うのは長さ (観測し直しの上限回数) だけで、execution の非公開の値の写しである。食い違えば、読み取りの応答の数が合わずテストが失敗する。
var reobservationDelays = [...]time.Duration{1 * time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second}

// elapsedAtOnce は、待つ時間を確かめないテストで、実時間を待たずに経過を知らせる。
func elapsedAtOnce(d time.Duration) <-chan time.Time {
	return (&delayRecorder{}).after(d)
}
