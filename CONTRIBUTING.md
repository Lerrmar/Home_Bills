# Разработка Home Bills

Начните с [AGENTS](AGENTS.md), [карты модулей](docs/MODULES.md) и [инвариантов](docs/INVARIANTS.md). Перед изменениями проверьте [план](docs/Home-Bills-technical-plan.md).

## Среда и проверки

- Go версии из go.mod (1.26.12), Wails, Node.js 22/24, Python 3; для нативной сборки Windows 10/11 x64 и WebView2 Runtime.
- `git config --local core.hooksPath .githooks`
- `cd frontend; npm ci; npm test; npm run typecheck; npx playwright install chromium; npm run test:dom` (Linux CI: install --with-deps; затем вернитесь в корень). Playwright — только dev, реальный Chromium с тестовым bridge; не замена Windows GUI.
- `go test ./...; go vet ./...; go test -race ./...` (race там, где поддерживается).
- `python -m unittest discover -s scripts -p 'test_*.py'` и аналогично для packaging.
- `python scripts/privacy_guard.py --index` перед коммитом.
- Локальная сборка Windows: `./build.ps1` в PowerShell. Упаковка: `packaging/release.ps1`; публикация только по отдельному согласованию владельца. Обычная CI проверяет сборку без публикации установщика.

## Область изменений

Пользовательские данные не должны попадать в checkout, Git, задачи и логи. Для ошибок используйте искусственный PDF/QR, синтетическую базу и обезличенные данные. Для новых изображений: снимок только синтетического интерфейса, визуальная проверка всего кадра, проверка SHA-256 и точный allowlist. Не добавляйте реальные реквизиты или платёжные QR.

Логика денежных сумм и миграций обязательна; неизвестное не заменяйте нулём. Параметры локального интерфейса не должны менять финансовые записи. Спорные изменения согласуйте до реализации. [Протокол аудита](docs/audit/README.md), [процедура выпуска](docs/privacy-release.md).

Стабильная линия начинается с 1.0.0. Не менять существующие теги/релизы и архивную ветку; следующие версии публиковать только по явной команде владельца. Непроверенные сценарии Windows сохраняются в [протоколе приёмки](docs/audit/windows-1.0.0-acceptance.md).
