package apply

import "time"

// elapsedAtOnce は、実時間を待たずに経過を知らせる。待つ時間は変更の実行の規則のため、apply のテストは確かめない。
func elapsedAtOnce(time.Duration) <-chan time.Time {
	elapsed := make(chan time.Time, 1)
	elapsed <- time.Time{}
	return elapsed
}
