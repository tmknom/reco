// Package invariant は、プログラムの不変条件が破れたときに処理を止める関数を意図ごとに名前を付けて持ち、止まった処理を境界で拾う関数を持つ。
// reco で panic を呼ぶのはこの package だけで、ほかの package での panic は lint の forbidigo が禁じる。
// panic を直接書くと、到達不能を表すのか失敗の処理を省いたのかを読み手が見分けられないため。
//
// どちらの関数も、戻り値のある関数の終端で return に書けるよう、型引数 R の値を返す形にしている。
// Go は自作の関数の呼び出しを関数の終端と認めず、ゼロ値の return を足すと既定値で埋める処理に見えるため。
package invariant

import (
	"fmt"
	"runtime/debug"
)

// BugReportURL は、reco の不具合を報告する先の URL。
const BugReportURL = "https://github.com/tmknom/reco/issues"

// bugReportRequest は、スタックより前に置く。利用者はエラーの1行目だけを読むことが多いため。
const bugReportRequest = "this is a bug in reco; report it at " + BugReportURL + " with this whole error"

// UnhandledCase は、定数を列挙する switch のどの case にも当たらない値 value で止まる。
// Go は列挙の値の集合を閉じられないため、lint の exhaustive が case の足し忘れを検出し、この関数が定義にない値を検出する。
// この関数で終える switch には default を置かない。lint の設定 (default-signifies-exhaustive) では、default が exhaustive の検査を止めるため。
// value の String は呼ばない。String 自身がこの関数で止まる型では、メッセージを作れないため。
func UnhandledCase[R any](value any) R {
	panic(fmt.Sprintf("invariant: unhandled case %#v of %T", value, value))
}

// Violated は、型で表せずに残った不変条件の破れで止まる。メッセージは format と args から fmt.Sprintf の規則で作る。
func Violated[R any](format string, args ...any) R {
	panic(fmt.Sprintf(format, args...))
}

// Catch は f を実行し、f が止まったら、その理由と止まった場所のスタックを error にして返す。止まらなければ nil を返す。
// 取り消せない副作用を始めたあとで、不具合のために止まっても、それまでの結果を示し切るための境界と、
// 止まった処理を終了コードが約束する値で終えるための、CLI のコマンドの実行の境界でだけ使う。
// この package の関数による停止に限らず、実行時エラー (nil map への代入など) も拾う。どちらも不具合で、境界の外へ出すと結果を失うため。
// 拾わずに終われば Go のランタイムが出したスタックを、不具合の報告に使えるよう error に添える。拾った値が error なら、errors.As で辿れるよう包む。
func Catch(f func()) (err error) {
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		stack := debug.Stack()
		if cause, ok := r.(error); ok {
			err = fmt.Errorf("internal error: %w; %s\n%s", cause, bugReportRequest, stack)
			return
		}
		err = fmt.Errorf("internal error: %v; %s\n%s", r, bugReportRequest, stack)
	}()
	f()
	return nil
}
