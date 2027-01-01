# Проверка зависимостей руководителем аудита

01.01.2027, исходники 0.8.1. Дополнение к независимому техническому отчёту. Список модулей проекта не изменялся.

| Проверка | Результат |
|---|---|
| npm audit --omit=dev --json | exit 0, 0 advisories в ответе настроенного реестра (14 зависимостей в metadata, включая optional/dev) |
| govulncheck 1.1.4, GOOS=windows GOARCH=amd64 CGO_ENABLED=0, -tags production ./... | exit 3, 40 сообщений на уровне символов, 17 дополнительных в импортируемых пакетах и 8 в требуемых модулях без найденных вызовов |
| Go toolchain | go1.24.13 |
| Указанный внешний модуль | golang.org/x/net@v0.35.0 |

В выводе сканера есть совпадения со стандартной библиотекой и x/net (часть совпадает в обоих). Инструмент выводит статические цепочки, но их наличие не доказывает, что непривилегированный пользователь может передать нужный вход, особенно в локальной Wails-сборке без сетевой автоматизации. Не считать 40 результатами эксплуатации. Не заявлять, что все версии или базы advisories исчерпывающие.

## Идентификаторы из вывода (ссылки на записи Go Vulnerability Database)
- [GO-2026-7052](https://pkg.go.dev/vuln/GO-2026-7052)
- [GO-2026-7051](https://pkg.go.dev/vuln/GO-2026-7051)
- [GO-2026-7049](https://pkg.go.dev/vuln/GO-2026-7049)
- [GO-2026-6866](https://pkg.go.dev/vuln/GO-2026-6866)
- [GO-2026-6860](https://pkg.go.dev/vuln/GO-2026-6860)
- [GO-2026-6859](https://pkg.go.dev/vuln/GO-2026-6859)
- [GO-2026-6809](https://pkg.go.dev/vuln/GO-2026-6809)
- [GO-2026-6617](https://pkg.go.dev/vuln/GO-2026-6617)
- [GO-2026-6613](https://pkg.go.dev/vuln/GO-2026-6613)
- [GO-2026-6612](https://pkg.go.dev/vuln/GO-2026-6612)
- [GO-2026-6611](https://pkg.go.dev/vuln/GO-2026-6611)
- [GO-2026-6610](https://pkg.go.dev/vuln/GO-2026-6610)
- [GO-2026-6609](https://pkg.go.dev/vuln/GO-2026-6609)
- [GO-2026-6608](https://pkg.go.dev/vuln/GO-2026-6608)
- [GO-2026-6607](https://pkg.go.dev/vuln/GO-2026-6607)
- [GO-2026-6605](https://pkg.go.dev/vuln/GO-2026-6605)
- [GO-2026-6603](https://pkg.go.dev/vuln/GO-2026-6603)
- [GO-2026-6218](https://pkg.go.dev/vuln/GO-2026-6218)
- [GO-2026-6090](https://pkg.go.dev/vuln/GO-2026-6090)
- [GO-2026-6088](https://pkg.go.dev/vuln/GO-2026-6088)
- [GO-2026-5972](https://pkg.go.dev/vuln/GO-2026-5972)
- [GO-2026-5856](https://pkg.go.dev/vuln/GO-2026-5856)
- [GO-2026-5039](https://pkg.go.dev/vuln/GO-2026-5039)
- [GO-2026-5037](https://pkg.go.dev/vuln/GO-2026-5037)
- [GO-2026-5030](https://pkg.go.dev/vuln/GO-2026-5030)
- [GO-2026-5029](https://pkg.go.dev/vuln/GO-2026-5029)
- [GO-2026-5028](https://pkg.go.dev/vuln/GO-2026-5028)
- [GO-2026-5027](https://pkg.go.dev/vuln/GO-2026-5027)
- [GO-2026-5026](https://pkg.go.dev/vuln/GO-2026-5026)
- [GO-2026-5025](https://pkg.go.dev/vuln/GO-2026-5025)
- [GO-2026-4971](https://pkg.go.dev/vuln/GO-2026-4971)
- [GO-2026-4947](https://pkg.go.dev/vuln/GO-2026-4947)
- [GO-2026-4946](https://pkg.go.dev/vuln/GO-2026-4946)
- [GO-2026-4918](https://pkg.go.dev/vuln/GO-2026-4918)
- [GO-2026-4870](https://pkg.go.dev/vuln/GO-2026-4870)
- [GO-2026-4865](https://pkg.go.dev/vuln/GO-2026-4865)
- [GO-2026-4601](https://pkg.go.dev/vuln/GO-2026-4601)
- [GO-2026-4441](https://pkg.go.dev/vuln/GO-2026-4441)
- [GO-2026-4440](https://pkg.go.dev/vuln/GO-2026-4440)
- [GO-2025-3595](https://pkg.go.dev/vuln/GO-2025-3595)

## DEP-01 (P1, приоритет проверки риска)

До 1.0 необходимо проверить применимость записей, подобрать поддерживаемый патч Go и совместимое обновление x/net/Wails, затем заново выполнить сканирование Windows production, сборку, Go test/vet/race и регрессию. Зафиксировать обоснование для оставшихся записей. Не обновлять автоматически на этапе аудита. Отдельно проверить Windows WebView2 Runtime, который не анализирует npm/govulncheck.
