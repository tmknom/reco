package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/tmknom/reco/internal/apply"
	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/present/jsonresult"
)

// writeFailureResultOnError は、JSON モードの利用者の操作 run を、ctx と結果を書く先 stdout を渡して実行する。
// run が stdout に何も書かずに失敗したら、失敗結果を書く。
// 書き込みを試みたあとに書かないのは、stdout を一つの JSON オブジェクトか空に保ち、不完全な結果のあとに別のオブジェクトを続けないため。
// 返すエラーは run のエラーのままにし、stderr のエラーの1行と失敗結果の message が同じエラーの文を示すようにする。
// run に ctx を渡すのは、中断の判定に使う ctx と run が実行に使う ctx を同じものにするため。
func writeFailureResultOnError(ctx context.Context, stdout io.Writer, run func(ctx context.Context, out io.Writer) error) error {
	out := &resultWriter{w: stdout}
	err := run(ctx, out)
	if err == nil || out.attempted {
		return err
	}
	if writeErr := jsonresult.Write(stdout, jsonresult.NewFailureResult(failureDetail(ctx, err))); writeErr != nil {
		return fmt.Errorf("%w; write the failure result: %w", err, writeErr)
	}
	return err
}

// resultWriter は、利用者の操作が結果の書き込みを試みたかを記録する。
type resultWriter struct {
	w         io.Writer
	attempted bool
}

func (r *resultWriter) Write(p []byte) (int, error) {
	r.attempted = true
	return r.w.Write(p)
}

// failureDetail は、ctx で実行した利用者の操作が結果を作れずに返した err を、JSON 表示仕様の失敗の分類にする。
// 中断は、err ではなく ctx が中断されたかで、ほかの分類より先に判定する。中断で終わった要求は通信の失敗を包み、
// 中断と同時に起きた gh の失敗は中断を包まないが、どちらも利用者が止めた実行で、再試行すべき失敗や認証情報の問題と取り違えさせないため。
// 観測操作の失敗は、失敗したリポジトリを運ぶ observation.Failure と、失敗の種類の両方を包むときに限る。
// 片方だけでは cause か repository の一方を示せず、受け手が cause で再試行を決めるため、分類できない失敗として扱う。
func failureDetail(ctx context.Context, err error) jsonresult.ErrorDetail {
	detail := jsonresult.ErrorDetail{Message: err.Error()}
	if ctx.Err() != nil {
		detail.Code = jsonresult.ErrorCodeInterrupted
		return detail
	}
	if errors.Is(err, errNoToken) {
		detail.Code = jsonresult.ErrorCodeCredentialsUnavailable
		return detail
	}
	if errors.Is(err, changeplan.ErrInvalidInput) {
		detail.Code = jsonresult.ErrorCodeInvalidInput
		return detail
	}
	if _, ok := errors.AsType[*apply.PresentationError](err); ok {
		detail.Code = jsonresult.ErrorCodePresentationFailed
		return detail
	}
	observationErr, isObservationErr := errors.AsType[*observation.Failure](err)
	if cause, ok := jsonresult.CauseOf(err); ok && isObservationErr {
		detail.Code = jsonresult.ErrorCodeObservationFailed
		detail.Cause = cause
		detail.Repository = observationErr.Repository.String()
		return detail
	}
	detail.Code = jsonresult.ErrorCodeInternalError
	return detail
}
