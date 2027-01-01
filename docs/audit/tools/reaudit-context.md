# Воспроизвести контекст уведомлений 0.9.6

Не часть продукта. Только новая синтетическая база; loopback 127.0.0.1:18725; требует отдельный Playwright с установленным Chromium. Не запускать на рабочем профиле. Даты теста 2026-02/03: часы стенда должны быть после апреля 2026; уведомления ограничены отображением первых 100, исходная проверка 01.01.2027. В bash из корня проекта:

    (cd frontend && npm test)
    mkdir -p .ui-check
    cp docs/audit/tools/reaudit-context.go.txt .ui-check/context-server.go
    go build -o .ui-check/context-server .ui-check/context-server.go
    d=$(mktemp -d .ui-check/context.XXXXXX)
    HB_MULTI_FIXTURE=1 .ui-check/context-server "$d/db" "$(realpath "$d")/synthetic.pdf"

В другом терминале запустить тест (Playwright доступен как отдельный локальный модуль; при необходимости задать абсолютный путь в HB_PLAYWRIGHT_MODULE, стандартный Chromium либо HB_CHROMIUM_PATH). Сохранённые скриншоты находятся в игнорируемом .ui-check. Сервер завершить Ctrl+C, тестовую папку удалять только вручную после проверки.

    node docs/audit/tools/reaudit-context.cjs

Не передавать пользовательские PDF и базы. Нативные системные диалоги имитированы, реальные операции выполняются локальным Go/SQLite. Никаких банковских платежей.
