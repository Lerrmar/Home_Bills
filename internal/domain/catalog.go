package domain

import (
	"errors"
	"math"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	ErrNotFound       = errors.New("Запись не найдена")
	ErrDuplicate      = errors.New("Такая запись уже существует, возможно в архиве")
	ErrInactiveParent = errors.New("Выберите действующий объект и поставщика")
)

type Property struct {
	ID         int64    `json:"id"`
	Name       string   `json:"name"`
	Address    string   `json:"address"`
	Area       *float64 `json:"area"`
	MergedInto *int64   `json:"mergedInto"`
	Aliases    []string `json:"aliases"`
	Active     bool     `json:"active"`
}

type Provider struct {
	ID      int64  `json:"id"`
	Code    string `json:"code"`
	Name    string `json:"name"`
	Website string `json:"website"`
	Active  bool   `json:"active"`
}

type Account struct {
	ID         int64  `json:"id"`
	PropertyID int64  `json:"propertyId"`
	ProviderID int64  `json:"providerId"`
	Number     string `json:"number"`
	Namespace  string `json:"namespace"`
	Label      string `json:"label"`
	Active     bool   `json:"active"`
}

type Catalog struct {
	Properties []Property `json:"properties"`
	Providers  []Provider `json:"providers"`
	Accounts   []Account  `json:"accounts"`
}

func textField(s *string, max int, required bool) bool {
	*s = strings.TrimSpace(*s)
	return (!required || *s != "") && utf8.ValidString(*s) && utf8.RuneCountInString(*s) <= max && strings.IndexFunc(*s, unicode.IsControl) == -1
}

func (p *Property) Normalize() error {
	if p.ID < 0 || !textField(&p.Name, 120, true) || !textField(&p.Address, 500, false) {
		return errors.New("Введите название объекта (до 120 символов) и корректный адрес")
	}
	if p.Area != nil && (math.IsNaN(*p.Area) || math.IsInf(*p.Area, 0) || *p.Area <= 0 || *p.Area > 1e9) {
		return errors.New("Площадь должна быть положительным числом или оставаться пустой")
	}
	return nil
}

func (p *Provider) Normalize() error {
	if p.ID < 0 || !textField(&p.Name, 120, true) || !textField(&p.Website, 500, false) {
		return errors.New("Введите корректное название поставщика (до 120 символов)")
	}
	if p.Website != "" {
		u, err := url.Parse(p.Website)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return errors.New("Сайт должен быть HTTPS-адресом без логина, параметров и фрагмента")
		}
	}
	return nil
}

func (a *Account) Normalize() error {
	if a.ID < 0 || a.PropertyID <= 0 || a.ProviderID <= 0 {
		return errors.New("Выберите объект и поставщика")
	}
	if !textField(&a.Number, 100, true) || !textField(&a.Namespace, 200, false) || !textField(&a.Label, 120, false) {
		return errors.New("Введите номер лицевого счёта (до 100 символов) и корректные дополнительные поля")
	}
	return nil
}
