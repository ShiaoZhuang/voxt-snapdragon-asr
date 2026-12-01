package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/sgl-project/sglang-omni/Voxt/internal/asr"
	"github.com/sgl-project/sglang-omni/Voxt/internal/core"
	"github.com/sgl-project/sglang-omni/Voxt/internal/helper"
	"github.com/sgl-project/sglang-omni/Voxt/internal/helper/proto"
	"github.com/sgl-project/sglang-omni/Voxt/internal/omni"
	"github.com/sgl-project/sglang-omni/Voxt/internal/session"
	"github.com/sgl-project/sglang-omni/Voxt/internal/settings"
	"github.com/sgl-project/sglang-omni/Voxt/internal/store"
)

type desktop struct {
	win                   *mygo.Window
	helper                helper.Supervisor
	rt                    *omni.Runtime
	sessions              *session.Manager
	snap                  session.Snapshot
	mic, shortcut, status string
	ready                 bool
	checking              bool
	sample                string
	speech                *omni.ASR
	smoke                 string
}

func main() {
	mygo.App.SetName("Snap-Voxt")
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	a := &desktop{status: "正在准备本地听写…"}
	mygo.App.WhenReady(func() {
		a.win = mygo.NewWindow(mygo.WindowOptions{Title: "Snap-Voxt", Width: 660, Height: 490, Content: ui.View(a.view)})
		a.win.Show()
		mygo.App.OnSecondInstance(func([]string, string) { a.win.Update(func() { a.win.Restore(); a.win.Show(); a.win.Focus() }) })
		a.start()
	})
	mygo.App.OnWindowAllClosed(func() { mygo.App.Quit() })
	mygo.App.OnQuit(func() {
		if a.sessions != nil {
			a.sessions.Cancel(a.sessions.Current().ID)
		}
		if a.helper != nil {
			a.helper.Stop()
		}
		if a.rt != nil {
			a.rt.Close()
		}
		if a.sessions != nil {
			a.sessions.Close()
		}
	})
	if mygo.App.Run() != nil {
		os.Exit(1)
	}
}

func profile(root string) {
	// Voxt always starts with the packaged profile, even on a developer machine.
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		upper := strings.ToUpper(key)
		for _, prefix := range []string{"VOXT", "GGML_", "LLAMA_", "OMNI_", "HF_", "HUGGINGFACE_"} {
			if strings.HasPrefix(upper, prefix) {
				os.Unsetenv(key)
				break
			}
		}
	}
	for key, val := range map[string]string{
		"VOXTNEW_DRAFT_BITS": "4", "VOXT_ASR_BACKEND": "hexagon", "VOXT_DRAFT_BACKEND": "hexagon", "VOXT_AUDIO_BACKEND": "hexagon",
		"GGML_HEXAGON_LIBHTP_DIR": filepath.Join(root, "backend"), "GGML_HEXAGON_DEVICES": "HTP0", "GGML_HEXAGON_OPBATCH": "2048",
		"GGML_HEXAGON_OPQUEUE": "8", "GGML_HEXAGON_OPFUSION": "1", "GGML_HEXAGON_OPPOLL": "0", "GGML_HEXAGON_PROFILE": "0",
		"LLAMA_ARG_BATCH": "2048", "LLAMA_ARG_UBATCH": "512", "LLAMA_ARG_LOG_VERBOSITY": "3",
	} {
		os.Setenv(key, val)
	}
}

func dictationConfig(speech *omni.ASR) session.Config {
	prefs := settings.Defaults()
	prefs.Privacy = settings.Privacy{}
	prefs.Features.Transcribe.Enhance = false
	prefs.Features.Transcribe.StreamingCacheMode = "enhanced"
	return session.Config{
		Self:   os.Getpid(),
		Locale: func() string { return "zh-Hans" },
		Resolve: func(context.Context, session.Kind, settings.Settings, bool) (session.Services, error) {
			return session.Services{ASR: speech, ASRInfo: session.Model{ID: omni.ASRAccurate, Name: "Qwen3-ASR 1.7B Q8_0"}}, nil
		},
		Settings: func() settings.Settings { return prefs },
	}
}

func (a *desktop) start() {
	exe, err := os.Executable()
	if err != nil {
		a.status = "无法定位安装目录。请重新安装。"
		return
	}
	root := filepath.Dir(exe)
	profile(root)
	for _, name := range []string{"voxtnew-helper.exe", "backend/qwen3_asr_server.exe", "backend/OpenCL.dll", "backend/libggml-htp-v73.so", "backend/libggml-htp.cat", "models/target.gguf", "models/mmproj.gguf", "models/draft-4.gguf"} {
		if f, e := os.Stat(filepath.Join(root, name)); e != nil || !f.Mode().IsRegular() {
			a.status = "缺少安装文件 " + name + "。请重新打开便携目录最外层的 Snap-Voxt.exe。"
			return
		}
	}
	a.rt = omni.NewRuntime(omni.Config{Binary: filepath.Join(root, "backend", "qwen3_asr_server.exe"), Snapdragon: true})
	models := filepath.Join(root, "models")
	speech, err := omni.NewASR(a.rt, omni.ASRAccurate, models)
	if err != nil {
		a.status = "无法打开本地模型。请重新安装。"
		return
	}
	speech = speech.WithDraft(models)
	a.speech = speech
	a.sample = filepath.Join(root, "test", "sample.wav")
	bus := core.NewBus()
	a.helper = helper.New(helper.Config{Bin: filepath.Join(root, "voxtnew-helper.exe"), Bus: bus, AppVersion: "1.5.1", OnNotify: func(m proto.Message) {
		if m.Method != proto.MethodHotkeyEvent {
			return
		}
		var e proto.HotkeyEventParams
		if m.DecodeParams(&e) == nil && e.Binding == "transcribe/0" && e.Phase == proto.PhaseTrigger {
			a.win.Update(func() { a.toggle(e.Front) })
		}
	}})
	cfg := dictationConfig(speech)
	cfg.Audio = session.HelperAudio{H: a.helper}
	cfg.Text = session.HelperText{H: a.helper}
	cfg.OnChange = func(s session.Snapshot) {
		a.win.Update(func() {
			if s.Rev > a.snap.Rev {
				a.snap = s
			}
		})
	}
	a.sessions = session.New(cfg)
	core.On(bus, func(e helper.StatusChanged) {
		a.win.Update(func() {
			a.ready = e.Status.State == helper.Ready
			if a.ready {
				a.status = "可以开始听写"
				go a.configure(e.Status.PID)
			} else {
				a.shortcut = ""
				a.mic = ""
				a.status = "正在连接录音助手…"
				if e.Status.State == helper.Failed {
					a.status = "录音助手启动失败。请关闭应用并重新打开。"
				}
			}
		})
	})
	if err := a.helper.Start(context.Background()); err != nil {
		a.status = "录音助手启动失败"
		return
	}
	speech.Warm()
}

func (a *desktop) configure(pid int) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	key := 57
	raw, err := a.helper.Call(ctx, "", proto.MethodHotkeyConfigure, proto.HotkeyConfigureParams{Bindings: []proto.HotkeyBinding{{ID: "transcribe/0", Key: &key, Behavior: "tap"}}}, nil)
	var hot proto.HotkeyStatus
	shortcut := "Caps Lock 未注册，可点击窗口按钮听写。"
	if err == nil && json.Unmarshal(raw, &hot) == nil && hot.Installed {
		shortcut = "Caps Lock 已就绪"
	}
	raw, err = a.helper.Call(ctx, "", proto.MethodPermissionsStatus, nil, nil)
	mic := "麦克风状态待录音确认"
	var permissions proto.PermissionsResult
	if err == nil && json.Unmarshal(raw, &permissions) == nil && permissions.Microphone == "denied" {
		mic = "请在 Windows 设置 → 隐私和安全性 → 麦克风中允许桌面应用访问。"
	}
	a.win.Update(func() {
		if a.helper.Status().PID == pid {
			a.shortcut = shortcut
			a.mic = mic
		}
	})
}

func (a *desktop) toggle(front *proto.App) {
	if !a.ready || a.checking || a.sessions == nil {
		return
	}
	s := a.sessions.Current()
	if s.State == session.Recording {
		a.sessions.Stop(s.ID)
		return
	}
	if s.State.Live() {
		return
	}
	r := session.StartRequest{Kind: store.KindTranscribe, Try: front == nil}
	if front != nil {
		r.Target = *front
		r.Try = front.PID == 0 || front.PID == os.Getpid()
	}
	if _, err := a.sessions.Start(r); err != nil {
		a.status = "上一次听写仍在处理中。"
	}
}

func (a *desktop) check() {
	a.checking = true
	a.smoke = "正在本机识别内置样音…"
	go func() {
		data, err := os.ReadFile(a.sample)
		msg := "未能读取内置样音，请重新运行离线安装程序。"
		if err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			res, err := a.speech.Transcribe(ctx, asr.FileRequest{Audio: data, Format: "wav", Lang: "zh"})
			msg = "样音识别失败，请确认系统已有骁龙 NPU 驱动，然后再试。"
			if err == nil {
				text := strings.Map(func(r rune) rune {
					if unicode.IsSpace(r) || unicode.IsPunct(r) {
						return -1
					}
					return r
				}, res.Text)
				if text == "今天的天气很好我们下午去公园散步晚上一起吃饭吧" {
					msg = "本机自检通过：样音转写与参考文字一致。"
				} else {
					msg = "样音已识别，结果与参考文字不同：" + res.Text
				}
			}
		}
		a.win.Update(func() { a.smoke = msg; a.checking = false })
	}()
}

func (a *desktop) view(c *ui.Context) {
	ui.Column(c).Padding(24).Gap(12).Children(func() {
		ui.Text(c, "语音听写").FontSize(26)
		ui.Text(c, "Qwen3-ASR 1.7B · 8 位 · 本机 Snapdragon HTP0 · 推理配置 1.5")
		ui.Text(c, "将光标放在目标输入框，点按 Caps Lock 开始，再按一次结束。")
		if a.shortcut != "" {
			ui.Text(c, a.shortcut)
		}
		if a.mic != "" {
			ui.Text(c, a.mic)
		}
		s := a.snap
		status := a.status
		switch s.State {
		case session.Recording:
			status = "正在录音"
		case session.Recognizing, session.Delivering:
			status = "正在完成听写…"
		case session.Done:
			status = "听写完成"
			if s.Inserted {
				status = "已输入原窗口"
			}
		case session.Failed:
			status = "听写失败，请检查麦克风权限和本机 NPU 驱动。"
			if s.Problem != nil {
				status += " (" + s.Problem.Code + ")"
			}
		case session.Cancelled:
			status = "已取消"
		}
		ui.Text(c, status)
		label := "在此试录"
		if s.State == session.Recording {
			label = "结束录音"
		}
		ui.Row(c).Gap(8).Children(func() {
			if ui.Button(c.Key("record"), label).Disabled(!a.ready || a.checking || (s.State.Live() && s.State != session.Recording)).Clicked() {
				a.toggle(nil)
			}
			if ui.Button(c.Key("self-test"), "本机自检").Disabled(a.speech == nil || s.State.Live() || a.checking).Clicked() {
				a.check()
			}
			if s.State.Live() && ui.Button(c.Key("cancel"), "取消").Clicked() {
				a.sessions.Cancel(s.ID)
			}
			if s.Result != "" && ui.Button(c.Key("copy"), "复制结果").Clicked() {
				mygo.Clipboard.WriteText(s.Result)
			}
		})
		if a.smoke != "" {
			ui.Text(c, a.smoke)
		}
		text := s.Result
		if text == "" {
			text = s.Partial
		}
		ui.Scroll(c.Key("text")).Grow(1).MinHeight(0).Children(func() { ui.Text(c, text) })
		ui.Text(c, "录音和识别均在本机进行。关闭窗口即退出。")
	})
}
