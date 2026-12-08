package settingdef

import "github.com/tmknom/reco/internal/setting"

// UnknownValueNotation は知らない値になる応答の表記で、Setting の取得で reco が知らない値として読む、ただ一つの応答を、利用者に示す表記 Notation で表したもの。
// 表示が、知らない値の汎用の文の代わりに、GitHub が返したものを示すために使う。
type UnknownValueNotation struct {
	Setting  setting.Key
	Notation string
}
