package main

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
)

const (
	noRuWindowsVoice = "No installed Windows voice speaks Russian."
	ruPreviewLine    = "Слушай, ты даже не представляешь. Тут каждый день что-то новое. То жара, то пробки на мосту, то аренда опять дороже. Ладно, чего тебе? Мне уже пора идти."
)

func init() {
	forkRu[noRuWindowsVoice] = "Среди установленных голосов Windows нет русского."
}

var (
	winSpeak = sapiSpeak
	winPool  = sapiVoicePool

	errNoWindowsVoice = errors.New("no installed Windows voice speaks")
	noVoiceTold       sync.Map
)

var sapiLocales = map[string]string{"en": "en-US", "es": "es-ES", "pt": "pt-BR", "fr": "fr-FR", "de": "de-DE", "it": "it-IT",
	"ru": "ru-RU", "zh": "zh-CN", "ja": "ja-JP", "ko": "ko-KR", "hi": "hi-IN", "ar": "ar-SA", "tr": "tr-TR", "id": "id-ID", "vi": "vi-VN"}

// sapiOfLang returns the voices whose culture in cultures, such as ru-RU, is of the language code. Where there is none,
// it returns every voice, and no voice for ru.
func sapiOfLang(voices [][2]string, cultures map[string]string, code string) [][2]string {
	var out [][2]string
	for _, v := range voices {
		if lang, _, _ := strings.Cut(cultures[v[0]], "-"); strings.EqualFold(lang, code) {
			out = append(out, v)
		}
	}
	if out == nil && code != "ru" {
		return voices
	}
	return out
}

// otherLangVoice reports whether spec, a voice of engine, is an installed Windows voice the chosen language does not use.
func otherLangVoice(engine, spec string) bool {
	if (engine != "windows" && engine != "qwen3tts") || strings.HasPrefix(spec, "qref:") || strings.HasPrefix(spec, "qpocket:") {
		return false
	}
	name, _, _ := parseVoiceSpecAny(spec)
	is := func(s string) bool { n, _, _ := parseVoiceSpecAny(s); return n == name }
	return slices.ContainsFunc(sapiInstalled(), func(v [2]string) bool { return v[0] == name }) &&
		!slices.ContainsFunc(append(winPool(true), winPool(false)...), is)
}

// windowsSay speaks text with the Windows voice of spec. Where spec names none, it takes the first voice of the
// language, a man's where male, and returns errNoWindowsVoice where there is none to use.
func windowsSay(text, spec string, male bool) (*PCM, error) {
	if name, _, _ := parseVoiceSpecAny(spec); name == "" {
		pool := winPool(male)
		if len(pool) == 0 {
			l := curLang()
			return nil, fmt.Errorf("%w %s: the line has no sound (add a %s voice in Windows Settings > Time & language > Speech)", errNoWindowsVoice, l.English, sapiLocales[l.Code])
		}
		spec = pool[0] + spec
	}
	return winSpeak(text, spec)
}

// noVoiceAgain reports whether err is a missing Windows voice already reported in this session.
func noVoiceAgain(err error) bool {
	if !errors.Is(err, errNoWindowsVoice) {
		return false
	}
	_, told := noVoiceTold.LoadOrStore(err.Error(), true)
	return told
}

// pocketSay is pocketSpeech for a language Pocket-TTS speaks, and errPocketNotUp for Russian.
func pocketSay(text, voice string) (*PCM, error) {
	if curLang().Code == "ru" {
		return nil, fmt.Errorf("%w: it does not speak Russian", errPocketNotUp)
	}
	return pocketSpeech(text, voice)
}

// voiceWithSex returns voice with the person's sex in its Pocket-TTS part with the language ru, where Pocket-TTS never
// speaks and that part only picks a man's or a woman's Windows voice.
func voiceWithSex(voice string, male bool) string {
	if curLang().Code != "ru" {
		return voice
	}
	sex := "pref:f:"
	if male {
		sex = "pref:m:"
	}
	if rest, ok := strings.CutPrefix(voice, "qref:"); ok {
		sk, _, _ := strings.Cut(rest, "|")
		return "qref:" + sk + "|" + sex
	}
	if strings.HasPrefix(voice, "qpocket:") {
		return "qpocket:" + sex
	}
	if C().TTSEngine == "pockettts" {
		return sex
	}
	return voice
}

// designPreview returns the text a designed voice says first and its language code.
func designPreview(n NPC) (text, lang string) {
	if curLang().Code == "ru" {
		return previewLine(n), "ru-RU"
	}
	return asciiOnly(previewLine(n)), "en-US"
}

// downsample lowers p's sample rate to rate through a windowed-sinc low-pass filter that removes what rate cannot carry.
func downsample(p *PCM, rate int) *PCM {
	step := float64(p.Rate) / float64(rate)
	half := int(math.Ceil(24 * step))
	taps := map[int][]float64{}
	out := &PCM{Rate: rate, Data: make([]int16, len(p.Data)*rate/p.Rate)}
	for i := range out.Data {
		mid, phase := i*p.Rate/rate, i*p.Rate%rate
		w := taps[phase]
		if w == nil {
			w = lowPass(half, float64(phase)/float64(rate), 0.9/step)
			taps[phase] = w
		}
		var sum, weights float64
		for j := max(0, mid-half); j <= min(len(p.Data)-1, mid+half); j++ {
			sum += w[j-mid+half] * float64(p.Data[j])
			weights += w[j-mid+half]
		}
		out.Data[i] = int16(math.Round(max(-32768, min(32767, sum/weights))))
	}
	return out
}

// lowPass returns the filter's 2*half+1 weights around a point shift samples after the middle one, with the cutoff cut
// as a share of the half sample rate.
func lowPass(half int, shift, cut float64) []float64 {
	w := make([]float64, 2*half+1)
	for i := range w {
		x := float64(i-half) - shift
		w[i] = 0.5 + 0.5*math.Cos(math.Pi*x/float64(half+1))
		if x != 0 {
			w[i] *= math.Sin(math.Pi*cut*x) / (math.Pi * cut * x)
		}
	}
	return w
}
