package plan

import "errors"

// ErrPlannedChanges は、変更予定を区別するよう求められた plan が、変更計画を書き終え、その変更計画が変更予定を持つことを表す。
// 処理の失敗ではなく、変更計画が適用不能な変更予定を持つときと、変更計画を書けなかったときには返さない。
var ErrPlannedChanges = errors.New("the change plan has planned changes")
