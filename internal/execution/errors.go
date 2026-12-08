package execution

import "errors"

// ErrInterruptedBeforeApproval は、承認の手段が成立を返したが、それまでに実行の中止を求められていたため、承認が成立しなかったこと。
var ErrInterruptedBeforeApproval = errors.New("interrupted before the approval was established")
