package main

// Toasts (src/renderer/src/components/common/toast.tsx): a message near the bottom of the window, by kind
// (success, info, warning, error) with its icon and its colored edge, git's own words under an error, an action
// when there is something to do next, and a button to close it.

import (
	"time"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// toastKind is what a toast tells of.
type toastKind string

const (
	toastSuccess toastKind = "success"
	toastInfo    toastKind = "info"
	toastWarning toastKind = "warning"
	toastError   toastKind = "error"
)

// toastDurations are how long each kind shows.
var toastDurations = map[toastKind]time.Duration{
	toastSuccess: 3500 * time.Millisecond,
	toastInfo:    3500 * time.Millisecond,
	toastWarning: 7 * time.Second,
	toastError:   9 * time.Second,
}

// toastOpts are what a toast may add to its message.
type toastOpts struct {
	detail string
	// action labels a button running onAction, which closes the toast.
	action   string
	onAction func()
	// sticky toasts show until closed.
	sticky bool
}

// notify shows a toast.
func (a *app) notify(kind toastKind, message string, opts toastOpts) {
	if a.window == nil {
		return
	}
	timeout := toastDurations[kind]
	if opts.sticky {
		timeout = -1
	} else if opts.action != "" {
		timeout = max(timeout, 7*time.Second)
	}
	a.window.AddToast(ui.Toast{Title: message, Description: opts.detail, Type: string(kind), Timeout: timeout, Action: opts.action, OnAction: opts.onAction})
}

// toast tells something of note.
func (a *app) toast(message string) { a.notify(toastInfo, message, toastOpts{}) }

// toastSuccess tells that something went through.
func (a *app) toastSuccess(message string) { a.notify(toastSuccess, message, toastOpts{}) }

// toastWarning tells of something to look at.
func (a *app) toastWarning(message string) { a.notify(toastWarning, message, toastOpts{}) }

// toastError tells what went wrong, git's own words under it.
func (a *app) toastError(err error) {
	message := shared.DescribeError(err)
	detail := errorDetail(err)
	if detail == message {
		detail = ""
	}
	a.notify(toastError, message, toastOpts{detail: detail})
}

// toastColors are the edge and icon colors of each kind.
var toastColors = map[toastKind]s.Color{toastSuccess: tk.Success, toastInfo: tk.Info, toastWarning: tk.Warning, toastError: tk.Danger}

// toastIcons are the icons of each kind.
var toastIcons = map[toastKind]string{toastSuccess: "circle-check", toastInfo: "info", toastWarning: "triangle-alert", toastError: "circle-x"}

// toastViewport draws the toasts above the status bar, in the middle, as Electron's.
func (a *app) toastViewport() {
	ui.ToastViewportBase(func(v ui.Element) {
		// It is as wide as the window: around the toasts, clicks are for what is under it.
		v.Style(s.Position(s.Absolute), s.Bottom(statusbarH+12), s.Left(0), s.Right(0), s.Align(s.Center), s.Gap(8), s.Width(s.Fill)).PassThrough(true)
	}, func(t ui.ToastParts) {
		kind := toastKind(t.Type)
		color, ok := toastColors[kind]
		if !ok {
			kind, color = toastInfo, tk.Info
		}
		t.Root.Style(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(10), s.Width(380), s.Padding(10, 8, 10, 12), s.Radius(radius),
			s.Background(tk.Bg2), s.BorderWidth(1), s.BorderColor(tk.BorderStrong), s.Overflow(s.Clip), s.Shadow(s.BoxShadow{Y: 4, Blur: 16, Color: s.RGBA(0, 0, 0, 0.35)}))
		ui.Box().Style(s.Width(3), s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0), s.Background(color))
		ui.Icon(icon(toastIcons[kind])).Style(s.Width(16), s.Height(16), s.NoShrink(true), s.Margin(1, 0, 0, 0), s.TextColor(color))
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(6)).Children(func() {
			ui.Text(t.Title).Style(s.LineHeight(1.4), s.TextColor(tk.Text0))
			if t.Description != "" {
				ui.Text(t.Description).Style(s.FontSize(fsXS), s.Font(fontMono), s.TextColor(tk.Text2), s.MaxLines(6))
			}
			if t.Action != "" {
				t.ActionButton().Style(cleanupLink, s.AlignSelf(s.Start)).Children(func() { ui.Text(t.Action) })
			}
		})
		t.CloseButton().Label("Close the notification").Style(remotesAction, s.Width(22), s.Height(22), s.NoShrink(true)).Children(func() { ui.Icon(icon("x")).Style(s.Width(14), s.Height(14)) })
	})
}
