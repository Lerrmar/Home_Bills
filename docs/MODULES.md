# Карта модулей Home Bills

Go/Wails/SQLite; интерфейс TypeScript, локальный WebView2.
Направление зависимостей: GUI / Desktop → app → domain + storage и специализированные модули.
Данные пользователей остаются в локальном хранилище.

| Задача | Где искать |
|---|---|
| Запуск, Wails bridge, жизненный цикл | `main_windows.go`, `desktop_windows.go` |
| Системный трей, автозапуск, окно | `background_windows.go`, `tray_windows.go`, `window_state_windows.go` |
| Отчёты и резервирование через Desktop | `desktop_reports_windows.go` |
| Обновления / перенос / Windows-файлы | `release_windows.go`, `internal/update/` |
| Сценарии приложения | `internal/app/` (service, catalog, documents, watch, payments, analytics, meters, notifications, backup, maintenance) |
| Модели и нормализация | `internal/domain/` |
| Импорт PDF, ожидание стабильности, переименование | `internal/importer/` |
| Текстовое распознавание, РТК, счётчики | `internal/recognition/` |
| Декодирование, разбор и рендер платёжного QR | `internal/paymentqr/` |
| SQLite, транзакции, миграции 001–010 | `internal/storage/`, `internal/storage/migrations/` |
| Аналитика и XLSX | `internal/analytics/` |
| HTML, навигация, настройки, автоимпорт | `frontend/src/index.html`, `main.ts`, `ui-state.ts` |
| Добровольная поддержка | `desktop_windows.go` (фиксированный developerSupportURL), `frontend/src/help.ts`, «О программе»; внешний браузер, без запросов приложения |
| Первый запуск и контекстная справка | `frontend/src/help.ts`, `index.html`, `paper.css`; только локальные UI-предпочтения, без новых записей в БД |
| Архив, сверка, платежи, справочники | `frontend/src/documents.ts`, `archive-model.ts`, `extract.ts`, `catalog.ts` |
| Группы и пагинация больших списков | `frontend/src/group-model.ts`, `group-list.ts` (12 заголовков, одна раскрытая группа; до 50 уведомлений, 25 итоговых строк статистики на странице) |
| Статистика, счётчики, уведомления | `frontend/src/analytics.ts`, `meters.ts`, `meter-model.ts`, `notifications.ts` |
| Стиль, Квитантик, анимации | `frontend/src/appearance.ts`, `paper.css`, `style.css`, `kvitan.webp` |
| Сборка, иконка, установщик, smoke | `build.ps1`, `packaging/`, `wails.json` |
| CI и конфиденциальность | `.github/workflows/release.yml`, `.githooks/`, `scripts/privacy_guard.py` |
| Тесты | Go `*_test.go` рядом с модулем; `frontend/tests/` (модели), `frontend/tests-dom/` (Chromium, Playwright dev-only; CI блокирует build), `scripts/test_*.py`, `packaging/test_*.py` |
| Аудит | `docs/audit/` — исторические доказательства, роли и чек-листы |

## Поток квитанции

Выбор файла/наблюдение папки → importer (PDF и SHA-256) → storage (оригинал и запись) → recognition + paymentqr → сверка и распределение → подтверждение либо черновик → обзор, архив, статистика.
Ручная оплата записывается отдельно, по лицевому счёту и расчётному периоду.
Переименование исходника допускается только для обработанного файла выбранной папки автоимпорта.

## Где менять поведение

- Новый формат PDF: recognition + обезличенные регрессии; не ослаблять проверку QR.
- Изменение денежных расчётов: domain/storage/analytics + тесты финансовых инвариантов.
- UI: соответствующий TS, HTML, CSS; не дублировать финансовые расчёты в оформлении.
- Изменение схемы: новая миграция и проверки старых баз, переносов и копий; не переписывать старые миграции.
- Выпуск: версия, ресурсы, CI и установщик только по согласованию.
