<p align="center">
  <a href="README.md#apisite">English</a> |
  <span>Pусский</span>
</p>

---

# apisite
> Платформа для веб-приложений, основанных на API

[![GoCard][gc1]][gc2]
 [![GitHub Release][gr1]][gr2]
 [![GitHub code size in bytes][sz0]]()
 [![GitHub license][gl1]][gl2]

[gc1]: https://goreportcard.com/badge/apisite/apisite
[gc2]: https://goreportcard.com/report/github.com/apisite/apisite
[gr1]: https://img.shields.io/github/release/apisite/apisite.svg
[gr2]: https://github.com/apisite/apisite/releases
[sz0]: https://img.shields.io/github/languages/code-size/apisite/apisite.svg
[gl1]: https://img.shields.io/github/license/apisite/apisite.svg
[gl2]: LICENSE

Проект [apisite](https://github.com/apisite/apisite) является примером реализации архитектуры, в которой бизнес-логика веб-приложения размещается в хранимом коде БД. Такая архитектура имеет следующие особенности:

* внешние (javascript) и внутренние (шаблоны HTML-страниц) потребители могут использовать общий комплект методов API
* наличие в БД метаданных хранимого кода позволяет документировать API на лету без парсинга или кодогенерации
* пакет изменений бизнес-логики может быть протестирован и загружен в приложение в рамках одной транзакции
* для добавления страницы на сайт достаточно скопировать файл с шаблоном и зарегистрировать его в БД (в подсистеме разграничения доступа)
* шлюз между потребителями и БД может быть независим от бизнес-логики и содержать только сервисные функции
* т.к. для потребителей не нужна строгая типизация данных, шлюз может ограничиться поддержкой только базовых типов значений

## Структура проекта

* [procapi](https://github.com/apisite/procapi) - библиотека доступа к хранимым функциям
* [apitpl](https://github.com/apisite/apitpl) - библиотека для шаблонов, использующих API
* [apisite](https://github.com/apisite/apisite) - приложение, объединяющее библиотеки procapi и apitpl
* [pomasql](https://github.com/pomasql/poma) - среда загрузки SQL-кода в БД Postgresql

## Пример приложения

* [app-enfist](https://github.com/apisite/app-enfist) - интерфейс управления настройками приложений проекта [dcape](https://github.com/dopos/dcape)

## Предыдущие версии

* [pgws](https://github.com/LeKovr/pgws) - первичная реализация архитектуры (perl, 2010)
* [dbrpc](https://github.com/LeKovr/dbrpc) - предварительная реализация JSON-RPC интерфейса (go, 2016) 

## Запуск

Нужны Go 1.26 или новее, PostgreSQL с каталогом методов
[`procapi`](https://github.com/apisite/procapi) и дерево шаблонов
[`apitpl`](https://github.com/apisite/apitpl). В [go.mod](go.mod) для обеих
библиотек закреплена версия `v0.4.0`.
Запускайте команды из каталога `apisite`.

```sh
make build
./apisite --version
./apisite --api.dsn='postgres://user@localhost/site' --fs.templates=tmpl --static=static
```

Параметры подключения также можно задать через `PGHOST`, `PGPORT`, `PGUSER`,
`PGPASSWORD` и `PGDATABASE`. При настройке пула через `--api.dsn` укажите
положительный интервал `pool_health_check_period`. Значения `pool_min_conns`
и `pool_min_idle_conns` должны лежать в диапазоне от нуля до `pool_max_conns`.

По умолчанию сервер слушает все интерфейсы
на порту 8080 (`:8080`). Для доступа только с этой машины задайте
`--http.listen=localhost:8080`. При пустом значении `--http.listen=` или
`HTTP_LISTEN=` операционная система выбирает свободный порт на всех интерфейсах.
Формат логов задаёт `--log.format=json` или
`--log.format=text`. SIGINT и SIGTERM запускают штатную остановку с таймаутом
`--server.grace`. Все параметры доступны через `./apisite --help`.

Параметры HTTP сгруппированы под `--http.*`. Вместо `--http_addr` и `HTTP_ADDR`
используйте `--http.listen` и `HTTP_LISTEN`. Для таймаутов чтения и записи
используйте `--http.rto` и `--http.wto`, для размера заголовков — `--http.maxheader`.

* В `--log.dest` попадают в том числе ошибки запуска после настройки логгера.
  Журнал HTTP-запросов по умолчанию отключён. Для записи в файл задайте
  `--http.access_log=access.log` или `HTTP_ACCESS_LOG=access.log`. Пустое
  значение включает вывод в stdout, `-` отключает журнал. В журнал попадает
  полный URI с параметрами запроса.
* По умолчанию методы доступны по адресу `/rpc/{method}`. Задайте
  `--rpc.prefix=/api/v1` или `RPC_PREFIX=/api/v1`, чтобы использовать
  `/api/v1/{method}`. Укажите абсолютный путь без завершающего слеша,
  параметров и URL-кодирования. Корневой путь `/` недопустим.
  Префикс и все вложенные пути зарезервированы для RPC. Если публичная
  страница явно занимает такой путь, сервер при запуске укажет файл шаблона
  и завершится с ошибкой. Общие маршруты и статика не перехватывают RPC.
* Схема PostgreSQL задаётся отдельно через `--api.schema` (по умолчанию
  `rpc`). Сервер загружает каталог при старте. GET-запросы к RPC
  и вызовы `api`, `api_map` в шаблонах доступны для методов с `is_ro=true`.
  POST принимает объект JSON размером до 1 МиБ по умолчанию. Лимит в байтах
  задаёт `--http.max_body_bytes` или `HTTP_MAX_BODY_BYTES`. Ноль отключает
  ограничение. При превышении сервер возвращает HTTP 413 с кодом
  `BODY_TOO_LARGE` в JSON. В GET пропущенный параметр сохраняет значение
  по умолчанию, `?arg` означает NULL, а `?arg=` — пустую строку.
* Страницы находятся в `tmpl/page`, включения в `tmpl/inc`, макет по умолчанию
  в `tmpl/layout/default.tmpl`. Например, `page/hello/__name.tmpl` задаёт путь
  `/hello/{name}`. Получить значение можно через `{{param "name"}}`.
  Флаг `--parse-always` перечитывает шаблоны при каждом запросе. Для изменения
  списка маршрутов нужен перезапуск.
* Если для GET или HEAD нет подходящей страницы, сервер ищет обычный файл
  в `static`. Для пути с завершающим `/` он ищет `index.html`. Пути с сегментами
  `.` и `..` после декодирования исключены из поиска. Флаг `--static=` отключает
  раздачу файлов. Для отсутствующих страниц сервер возвращает HTTP 404
  с шаблоном `page/.404.tmpl` или стандартным текстом.

Для каждого запроса создаётся [`tplfunc.Meta`](tplfunc/tplfunc.go).
Встроенная `httptpl.Meta` хранит параметры HTTP-ответа, а вложенная в неё
`apitpl.Meta` — заголовок, макет и ошибку страницы. Страница может вызвать
`{{.SetTitle "Главная"}}`, `{{.AddJS "app.js"}}` и `{{.AddCSS "site.css"}}`.
Макет получает тот же объект и читает поля `.Title`, `.JS` и `.CSS`.

В макетах замените `{{content | HTML}}` на `{{content}}`, например
`<main>{{content}}</main>`. Функция `HTML` удалена. Как HTML вставляется
только готовая страница. Параметры запроса и результаты RPC выводите
напрямую, например `{{param "name"}}` или `{{api "echo"}}`, чтобы сохранить
контекстное экранирование.

В шаблонах используйте `{{range iterator 1 3}}{{.}}{{end}}` для перебора
целых чисел. Имя `interator` исправлено на `iterator`. Функции `api` и
`api_map` возвращают значение напрямую, вспомогательный вызов `ref` убран.
В Go функция `Pager` возвращает `[]Page`, а `AddCSS` и `AddJS` — строку.

## Проверка и сборка образа

```sh
make test
TEST_DATABASE='postgres://user@localhost/test' make test-db
docker build -t apisite .
```

Интеграционный тест запускает сервер на локальном порту и создаёт временную
схему в тестовой БД. Пользователю нужно право CREATE в этой БД. Определения
каталога и методов находятся в [rpc.sql](app/testdata/rpc.sql). После теста
схема удаляется. Тест проверяет оба префикса RPC, лимиты POST, откат записи
при ошибке кодирования JSON, отмену запроса и штатную остановку сервера.

Docker и CI используют те же версии модулей, что и локальная сборка.
В контейнере сервер слушает `:8080`, рабочий каталог — `/opt/apisite`.
По тегам релизов собирается образ `ghcr.io/apisite/apisite` для Linux
на amd64 и arm64.

## License

The MIT License (MIT), see [LICENSE](LICENSE).

Copyright (c) 2018 Aleksei Kovrizhkin <lekovr+apisite@gmail.com>

