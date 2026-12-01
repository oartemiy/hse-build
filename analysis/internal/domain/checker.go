package domain

import "fmt"

// Rule — одна проверка «на собираемость» (паттерн Strategy).
// Новая проверка = новый тип, реализующий этот интерфейс; движок не меняется.
type Rule interface {
	Name() string
	Check(p Project) CheckResult
}

// LanguageProfile — набор правил для конкретного языка (Strategy второго уровня).
// Score говорит, насколько проект похож на этот язык (0 — совсем не похож).
type LanguageProfile interface {
	Language() Language
	Score(p Project) int
	Rules() []Rule
}

// BuildChecker — доменный сервис: прогоняет общие правила, определяет язык
// и добавляет правила его профиля.
type BuildChecker struct {
	common   []Rule
	profiles []LanguageProfile
}

func NewBuildChecker(common []Rule, profiles []LanguageProfile) *BuildChecker {
	return &BuildChecker{common: common, profiles: profiles}
}

// Check возвращает определённый язык и результаты всех применённых проверок.
func (c *BuildChecker) Check(p Project) (Language, []CheckResult) {
	results := make([]CheckResult, 0, len(c.common)+4)
	blocked := false
	for _, r := range c.common {
		res := r.Check(p)
		results = append(results, res)
		blocked = blocked || res.Failed()
	}
	// Пустой, битый или неподдерживаемый файл: искать в нём язык бессмысленно.
	if blocked {
		return LanguageUnknown, results
	}

	profile, score := c.detect(p)
	if profile == nil {
		return LanguageUnknown, append(results, CheckResult{
			Name: "source_code", Severity: SeverityCritical,
			Message: "не найдено исходного кода на поддерживаемом языке (только документация или посторонние файлы?)",
		})
	}
	results = append(results, CheckResult{
		Name: "source_code", Passed: true, Severity: SeverityCritical,
		Message: fmt.Sprintf("язык: %s, файлов с исходным кодом: %d", profile.Language(), score),
	})
	for _, r := range profile.Rules() {
		results = append(results, r.Check(p))
	}
	return profile.Language(), results
}

// detect выбирает профиль с наибольшим Score; при равенстве — первый в списке.
func (c *BuildChecker) detect(p Project) (LanguageProfile, int) {
	var best LanguageProfile
	bestScore := 0
	for _, pr := range c.profiles {
		if s := pr.Score(p); s > bestScore {
			best, bestScore = pr, s
		}
	}
	return best, bestScore
}
