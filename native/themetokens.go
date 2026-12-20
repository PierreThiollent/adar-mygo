// Code generated from src/renderer/src/styles/theme.css (the Basoa palette); edit the tokens there or by hand.

package main

import s "github.com/egoist/mygo/style"

// tokens are the colours of Adar's themes, each the pair of Eguna (day, light) and Gaua (night, dark) that resolves
// in the window's theme as it paints.
type tokens struct {
	Chrome                s.Color
	Bg0                   s.Color
	Bg1                   s.Color
	Bg2                   s.Color
	Bg3                   s.Color
	Bg4                   s.Color
	BgInput               s.Color
	BgOverlay             s.Color
	Border                s.Color
	BorderStrong          s.Color
	Text0                 s.Color
	Text1                 s.Color
	Text2                 s.Color
	Text3                 s.Color
	Accent                s.Color
	AccentFill            s.Color
	AccentHover           s.Color
	AccentText            s.Color
	AccentEdge            s.Color
	AccentSoft            s.Color
	AccentLine            s.Color
	Link                  s.Color
	Focus                 s.Color
	LogoMark              s.Color
	Danger                s.Color
	DangerSoft            s.Color
	DangerText            s.Color
	Warning               s.Color
	WarningSoft           s.Color
	Success               s.Color
	Info                  s.Color
	FileAdded             s.Color
	FileDeleted           s.Color
	FileModified          s.Color
	FileRenamed           s.Color
	FileConflict          s.Color
	DiffAddBg             s.Color
	DiffAddStrong         s.Color
	DiffDelBg             s.Color
	DiffDelStrong         s.Color
	DiffHunkBg            s.Color
	DiffGutter            s.Color
	RefLocal              s.Color
	RefRemote             s.Color
	RefTag                s.Color
	RefHead               s.Color
	RefStash              s.Color
	Lane1                 s.Color
	Lane2                 s.Color
	Lane3                 s.Color
	Lane4                 s.Color
	Lane5                 s.Color
	Lane6                 s.Color
	Lane1Ink              s.Color
	Lane2Ink              s.Color
	Lane3Ink              s.Color
	Lane4Ink              s.Color
	Lane5Ink              s.Color
	Lane6Ink              s.Color
	OnLane                s.Color
	Scrollbar             s.Color
	GroupFern             s.Color
	GroupMoss             s.Color
	GroupSea              s.Color
	GroupHeather          s.Color
	GroupEmber            s.Color
	GroupSun              s.Color
	GroupBone             s.Color
	GroupMist             s.Color
	GroupFernInk          s.Color
	GroupMossInk          s.Color
	GroupSeaInk           s.Color
	GroupHeatherInk       s.Color
	GroupEmberInk         s.Color
	GroupSunInk           s.Color
	GroupBoneInk          s.Color
	GroupMistInk          s.Color
	TermBg                s.Color
	TermFg                s.Color
	TermCursor            s.Color
	TermSelection         s.Color
	TermSelectionInactive s.Color
	TermScrollbar         s.Color
	TermScrollbarHover    s.Color
	TermMatch             s.Color
	TermMatchActive       s.Color
	TermBlack             s.Color
	TermRed               s.Color
	TermGreen             s.Color
	TermYellow            s.Color
	TermBlue              s.Color
	TermMagenta           s.Color
	TermCyan              s.Color
	TermWhite             s.Color
	TermBrightBlack       s.Color
	TermBrightRed         s.Color
	TermBrightGreen       s.Color
	TermBrightYellow      s.Color
	TermBrightBlue        s.Color
	TermBrightMagenta     s.Color
	TermBrightCyan        s.Color
	TermBrightWhite       s.Color
	StateWorking          s.Color
	StateWorkingInk       s.Color
	StateWorkingPulse     s.Color
	StateNeedsYou         s.Color
	StateNeedsYouInk      s.Color
	StateNeedsYouSoft     s.Color
	StateFinished         s.Color
	StateFinishedInk      s.Color
}

// tk is Adar's palette.
var tk = tokens{
	Chrome:                s.LightDark(s.Hex("#e6e3d8"), s.Hex("#050706")),
	Bg0:                   s.LightDark(s.Hex("#fbfaf6"), s.Hex("#0a0d0c")),
	Bg1:                   s.LightDark(s.Hex("#f3f1ea"), s.Hex("#0e1211")),
	Bg2:                   s.LightDark(s.Hex("#ebe8de"), s.Hex("#131817")),
	Bg3:                   s.LightDark(s.Hex("#e2ded2"), s.Hex("#1b2220")),
	Bg4:                   s.LightDark(s.Hex("#d8d3c5"), s.Hex("#232b28")),
	BgInput:               s.LightDark(s.Hex("#ffffff"), s.Hex("#0a0d0c")),
	BgOverlay:             s.LightDark(s.RGBA(20, 30, 22, 0.3), s.RGBA(5, 7, 6, 0.72)),
	Border:                s.LightDark(s.RGBA(20, 30, 22, 0.11), s.RGBA(214, 240, 222, 0.085)),
	BorderStrong:          s.LightDark(s.RGBA(20, 30, 22, 0.2), s.RGBA(214, 240, 222, 0.16)),
	Text0:                 s.LightDark(s.Hex("#0c110e"), s.Hex("#f3f6f1")),
	Text1:                 s.LightDark(s.Hex("#2d3631"), s.Hex("#cad3cb")),
	Text2:                 s.LightDark(s.Hex("#4a554e"), s.Hex("#95a198")),
	Text3:                 s.LightDark(s.Hex("#66716a"), s.Hex("#77837c")),
	Accent:                s.LightDark(s.Hex("#3f6a06"), s.Hex("#c5f56a")),
	AccentFill:            s.Hex("#c5f56a"),
	AccentHover:           s.LightDark(s.Hex("#b6ec52"), s.Hex("#d4f98a")),
	AccentText:            s.Hex("#0b1104"),
	AccentEdge:            s.LightDark(s.RGBA(63, 106, 6, 0.45), s.Transparent),
	AccentSoft:            s.LightDark(s.RGBA(63, 106, 6, 0.09), s.RGBA(197, 245, 106, 0.1)),
	AccentLine:            s.LightDark(s.RGBA(63, 106, 6, 0.45), s.RGBA(197, 245, 106, 0.4)),
	Link:                  s.LightDark(s.Hex("#3f6a06"), s.Hex("#c5f56a")),
	Focus:                 s.LightDark(s.RGBA(63, 106, 6, 0.55), s.RGBA(197, 245, 106, 0.6)),
	LogoMark:              s.LightDark(s.Hex("#3f6a06"), s.Hex("#c5f56a")),
	Danger:                s.LightDark(s.Hex("#c4471b"), s.Hex("#ff8c5f")),
	DangerSoft:            s.LightDark(s.RGBA(196, 71, 27, 0.1), s.RGBA(255, 140, 95, 0.14)),
	DangerText:            s.LightDark(s.Hex("#ffffff"), s.Hex("#1a0903")),
	Warning:               s.LightDark(s.Hex("#9a6a00"), s.Hex("#ffd36e")),
	WarningSoft:           s.LightDark(s.RGBA(154, 106, 0, 0.12), s.RGBA(255, 211, 110, 0.14)),
	Success:               s.LightDark(s.Hex("#12825f"), s.Hex("#46e2b4")),
	Info:                  s.LightDark(s.Hex("#1f6fd1"), s.Hex("#6cb4ff")),
	FileAdded:             s.LightDark(s.Hex("#12825f"), s.Hex("#46e2b4")),
	FileDeleted:           s.LightDark(s.Hex("#c4471b"), s.Hex("#ff8c5f")),
	FileModified:          s.LightDark(s.Hex("#8a6400"), s.Hex("#ffd36e")),
	FileRenamed:           s.LightDark(s.Hex("#1f6fd1"), s.Hex("#6cb4ff")),
	FileConflict:          s.LightDark(s.Hex("#b3300f"), s.Hex("#ff6a3d")),
	DiffAddBg:             s.LightDark(s.RGBA(18, 130, 95, 0.09), s.RGBA(70, 226, 180, 0.09)),
	DiffAddStrong:         s.LightDark(s.RGBA(18, 130, 95, 0.22), s.RGBA(70, 226, 180, 0.26)),
	DiffDelBg:             s.LightDark(s.RGBA(196, 71, 27, 0.09), s.RGBA(255, 140, 95, 0.09)),
	DiffDelStrong:         s.LightDark(s.RGBA(196, 71, 27, 0.22), s.RGBA(255, 140, 95, 0.28)),
	DiffHunkBg:            s.LightDark(s.RGBA(31, 111, 209, 0.06), s.RGBA(108, 180, 255, 0.07)),
	DiffGutter:            s.LightDark(s.Hex("#f3f1ea"), s.Hex("#0c100f")),
	RefLocal:              s.LightDark(s.Hex("#1f6fd1"), s.Hex("#6cb4ff")),
	RefRemote:             s.LightDark(s.Hex("#5d6862"), s.Hex("#95a198")),
	RefTag:                s.LightDark(s.Hex("#6b5a3a"), s.Hex("#eee6d4")),
	RefHead:               s.LightDark(s.Hex("#3f6a06"), s.Hex("#c5f56a")),
	RefStash:              s.LightDark(s.Hex("#5b3cc0"), s.Hex("#b595ff")),
	Lane1:                 s.LightDark(s.Hex("#5f9a12"), s.Hex("#c5f56a")),
	Lane2:                 s.LightDark(s.Hex("#12a07a"), s.Hex("#46e2b4")),
	Lane3:                 s.LightDark(s.Hex("#2b7fe0"), s.Hex("#6cb4ff")),
	Lane4:                 s.LightDark(s.Hex("#7b55e0"), s.Hex("#b595ff")),
	Lane5:                 s.LightDark(s.Hex("#e0612e"), s.Hex("#ff8c5f")),
	Lane6:                 s.LightDark(s.Hex("#c79200"), s.Hex("#ffd36e")),
	Lane1Ink:              s.LightDark(s.Hex("#3f6a06"), s.Hex("#c5f56a")),
	Lane2Ink:              s.LightDark(s.Hex("#0c684f"), s.Hex("#46e2b4")),
	Lane3Ink:              s.LightDark(s.Hex("#1b5fb0"), s.Hex("#6cb4ff")),
	Lane4Ink:              s.LightDark(s.Hex("#5b3cc0"), s.Hex("#b595ff")),
	Lane5Ink:              s.LightDark(s.Hex("#a8461c"), s.Hex("#ff8c5f")),
	Lane6Ink:              s.LightDark(s.Hex("#8a6400"), s.Hex("#ffd36e")),
	OnLane:                s.LightDark(s.Hex("#ffffff"), s.Hex("#0b1104")),
	Scrollbar:             s.LightDark(s.Hex("#d0cbbb"), s.Hex("#27302d")),
	GroupFern:             s.LightDark(s.Hex("#5f9a12"), s.Hex("#c5f56a")),
	GroupMoss:             s.LightDark(s.Hex("#12a07a"), s.Hex("#46e2b4")),
	GroupSea:              s.LightDark(s.Hex("#2b7fe0"), s.Hex("#6cb4ff")),
	GroupHeather:          s.LightDark(s.Hex("#7b55e0"), s.Hex("#b595ff")),
	GroupEmber:            s.LightDark(s.Hex("#e0612e"), s.Hex("#ff8c5f")),
	GroupSun:              s.LightDark(s.Hex("#c79200"), s.Hex("#ffd36e")),
	GroupBone:             s.LightDark(s.Hex("#a08c66"), s.Hex("#eee6d4")),
	GroupMist:             s.LightDark(s.Hex("#5d6862"), s.Hex("#95a198")),
	GroupFernInk:          s.LightDark(s.Hex("#3f6a06"), s.Hex("#c5f56a")),
	GroupMossInk:          s.LightDark(s.Hex("#0c684f"), s.Hex("#46e2b4")),
	GroupSeaInk:           s.LightDark(s.Hex("#1b5fb0"), s.Hex("#6cb4ff")),
	GroupHeatherInk:       s.LightDark(s.Hex("#5b3cc0"), s.Hex("#b595ff")),
	GroupEmberInk:         s.LightDark(s.Hex("#a8461c"), s.Hex("#ff8c5f")),
	GroupSunInk:           s.LightDark(s.Hex("#8a6400"), s.Hex("#ffd36e")),
	GroupBoneInk:          s.LightDark(s.Hex("#6b5a3a"), s.Hex("#eee6d4")),
	GroupMistInk:          s.LightDark(s.Hex("#4a554e"), s.Hex("#a9b4ac")),
	TermBg:                s.LightDark(s.Hex("#fbfaf6"), s.Hex("#0a0d0c")),
	TermFg:                s.LightDark(s.Hex("#2d3631"), s.Hex("#cad3cb")),
	TermCursor:            s.LightDark(s.Hex("#0c110e"), s.Hex("#f3f6f1")),
	TermSelection:         s.LightDark(s.RGBA(63, 106, 6, 0.2), s.RGBA(197, 245, 106, 0.26)),
	TermSelectionInactive: s.LightDark(s.RGBA(20, 30, 22, 0.1), s.RGBA(214, 240, 222, 0.14)),
	TermScrollbar:         s.LightDark(s.RGBA(20, 30, 22, 0.16), s.RGBA(214, 240, 222, 0.14)),
	TermScrollbarHover:    s.LightDark(s.RGBA(20, 30, 22, 0.3), s.RGBA(214, 240, 222, 0.26)),
	TermMatch:             s.LightDark(s.Hex("#dfe8c4"), s.Hex("#33401f")),
	TermMatchActive:       s.LightDark(s.Hex("#f2d27a"), s.Hex("#7a5c00")),
	TermBlack:             s.LightDark(s.Hex("#0c110e"), s.Hex("#1b2220")),
	TermRed:               s.LightDark(s.Hex("#c4471b"), s.Hex("#ff8c5f")),
	TermGreen:             s.LightDark(s.Hex("#12825f"), s.Hex("#46e2b4")),
	TermYellow:            s.LightDark(s.Hex("#8a6400"), s.Hex("#ffd36e")),
	TermBlue:              s.LightDark(s.Hex("#1f6fd1"), s.Hex("#6cb4ff")),
	TermMagenta:           s.LightDark(s.Hex("#5b3cc0"), s.Hex("#b595ff")),
	TermCyan:              s.LightDark(s.Hex("#0f7c8a"), s.Hex("#6fd8e0")),
	TermWhite:             s.LightDark(s.Hex("#66716a"), s.Hex("#cad3cb")),
	TermBrightBlack:       s.LightDark(s.Hex("#66716a"), s.Hex("#77837c")),
	TermBrightRed:         s.LightDark(s.Hex("#a8461c"), s.Hex("#ffa988")),
	TermBrightGreen:       s.LightDark(s.Hex("#0c684f"), s.Hex("#7af0cc")),
	TermBrightYellow:      s.LightDark(s.Hex("#6f5000"), s.Hex("#ffe19a")),
	TermBrightBlue:        s.LightDark(s.Hex("#1b5fb0"), s.Hex("#9ccbff")),
	TermBrightMagenta:     s.LightDark(s.Hex("#4a2fa3"), s.Hex("#cbb5ff")),
	TermBrightCyan:        s.LightDark(s.Hex("#0b6470"), s.Hex("#9be7ec")),
	TermBrightWhite:       s.LightDark(s.Hex("#2d3631"), s.Hex("#f3f6f1")),
	StateWorking:          s.LightDark(s.Hex("#7b55e0"), s.Hex("#b595ff")),
	StateWorkingInk:       s.LightDark(s.Hex("#5b3cc0"), s.Hex("#b595ff")),
	StateWorkingPulse:     s.LightDark(s.RGBA(123, 85, 224, 0.45), s.RGBA(181, 149, 255, 0.55)),
	StateNeedsYou:         s.LightDark(s.Hex("#c79200"), s.Hex("#ffd36e")),
	StateNeedsYouInk:      s.LightDark(s.Hex("#8a6400"), s.Hex("#ffd36e")),
	StateNeedsYouSoft:     s.LightDark(s.RGBA(199, 146, 0, 0.22), s.RGBA(255, 211, 110, 0.22)),
	StateFinished:         s.LightDark(s.Hex("#12a07a"), s.Hex("#46e2b4")),
	StateFinishedInk:      s.LightDark(s.Hex("#0c684f"), s.Hex("#46e2b4")),
}
