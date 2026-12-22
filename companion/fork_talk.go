package main

import (
	"maps"
	"strings"
	"time"
	"unicode/utf8"
)

const qwenLabel = "Qwen3-TTS (local)"

func init() {
	for _, w := range strings.Fields(`больше будем будет будешь будто будут бывает быстро вашего вашей вечер вечером видел видела видишь вместе вокруг
		вообще время вроде всегда всего вчера говорит говоришь говорю говорят господи давай давайте далеко делает
		делаешь делал делала делать джейсон долго должен должна домой другая другие другой думаешь думал думала
		думаю ждать завтра зачем здесь знает знаете знаешь значит знают именно иногда каждый кажется какая какие
		какого какой когда конечно которая которое которые который кстати ладно лусия лучше людей люсия между меньше
		места место много могут моего можем может можешь можно наверно наверное надеюсь назад называй нашего нашей
		нибудь никогда никого никто ничего ничто нормально нравится нужен нужна нужно нужны обычно однако около опять
		отсюда очень парень первый перед пожалуйста пойдем пойдём пойти полный помнишь понимаешь понимаю понял поняла
		понятно после потом потому почему почти правда правильно привет просто против прямо пусть ребят ребята самое
		самом самый своего своей своём сделал сделать сделаю сегодня сейчас скажешь скажи сказал сказала сказать сколько
		скорее скоро слишком слушай смотри смотришь снова собой совсем спасибо сразу стоит такая такие таким такого
		такое такой твоего твоей твоих твоём теперь тобой тогда только точно тысяч уверен уверена утром хватит хорошая
		хороший хорошо хотел хотела хотеть хотите хотят хочет хочешь через чтобы этого этому`) {
		topicStop[w], stopWordsVN[w] = true, true
	}
	const pocket = "Pocket-TTS (free, local, CPU)"
	key := strings.Replace(qwenLabel, "3", "#", 1)
	forkRu[key] = "Qwen#-TTS (локально)"
	more := map[string]string{}
	for k, v := range forkRu {
		if strings.HasPrefix(k, "Voices: "+pocket) {
			more[strings.Replace(k, pocket, key, 1)] = strings.Replace(v, forkRu[pocket], forkRu[key], 1)
		}
	}
	maps.Copy(forkRu, more)
}

// playerSaidIt reports that a speech trigger quotes a line the player says to the one who answers, alone, in a group
// or from out of sight.
func playerSaidIt(trigger string) bool {
	t, ok := strings.CutPrefix(strings.TrimPrefix(trigger, "("), playerName())
	t = strings.TrimPrefix(t, ", hidden,")
	return ok && (strings.HasPrefix(t, " says to ") || strings.HasPrefix(t, " whispers to ")) || strings.HasPrefix(trigger, "A voice from somewhere out of sight says: ")
}

// companionChimes reports whether a companion the last line was not said to may speak next. chain counts the lines since
// the player's own: only the first round has a chance, 25 percent after a line to the player and 50 percent after one to
// someone else. r is a random number in [0, 1).
func companionChimes(chain int, lastTarget string, r float64) bool {
	return chain <= 1 && r < map[bool]float64{true: 0.25, false: 0.5}[lastTarget == "player"]
}

// emoteTime returns how long the emote that goes with a spoken line plays.
func emoteTime(speech string) time.Duration {
	return time.Duration(2500+70*utf8.RuneCountInString(speech)) * time.Millisecond
}
