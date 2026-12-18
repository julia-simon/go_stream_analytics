# Go Stream Analytics

Учебный сервис для приёма телеметрии и обнаружения аномалий. Go-сервис принимает JSON, передаёт события через буферизованный канал четырём воркерам на pod и вычисляет скользящее среднее и z-score для RPS. Redis хранит последнюю метрику. Prometheus опрашивает каждый pod отдельно, Grafana отображает показатели нагрузки и HPA, Alertmanager принимает алерт о всплеске аномалий.

## Что проверено

| Сценарий | Успешных RPS | Ошибки | Клиентский p95 |
| --- | ---: | ---: | ---: |
| Minikube, нагрузка Locust 5 мин (цель 500 RPS) | 498,69 | 0 из 148 645 | 63 мс |
| Minikube, Vegeta 1 мин, версия 1.2 | 966,22 | 4 996 из 63 000 (HTTP 503) | 105,75 мс |
| Локальный Go-процесс с Redis, Vegeta 1 мин | 1049,94 | 0 из 62 998 | 47,17 мс |

В пятиминутном тесте HPA увеличил число реплик с 2 до 4 и до 5, после прекращения нагрузки уменьшил его до 3 и до 2. Успешный HTTP-запрос означает приём события в очередь (HTTP 202). Обработанные события учитывает отдельный счётчик `ingested_metrics_total`. Пятиминутный прогон дал среднюю задержку 24,26 мс. Доступность за длительный период не измерялась.

## Запуск на Ubuntu

Понадобятся Go 1.27.4, Docker и Docker Compose v2. Для Kubernetes также нужны Minikube, Helm и Docker-драйвер Minikube. Стенд проверялся на Ubuntu 22.04 и Minikube 1.39.0.

```bash
go test -v -count=1 ./...
docker compose up -d redis
docker compose exec -T redis redis-cli ping
PORT=18083 go run .
```

Во втором терминале:

```bash
curl -i http://127.0.0.1:18083/health
curl -i http://127.0.0.1:18083/api/v1/metrics \
  -H 'Content-Type: application/json' \
  -d '{"timestamp":0,"cpu":42,"rps":120}'
sleep 1
curl http://127.0.0.1:18083/analyze
curl http://127.0.0.1:18083/api/v1/metrics/latest
curl http://127.0.0.1:18083/metrics
```

| Переменная | По умолчанию | Назначение |
| --- | --- | --- |
| `PORT` | `8080` | Порт HTTP |
| `REDIS_HOST`, `REDIS_PORT` | `localhost`, `6379` | Адрес Redis |
| `REDIS_PASSWORD`, `REDIS_DB` | пусто, `0` | Доступ к Redis и номер БД |
| `ANALYTICS_WINDOW`, `Z_THRESHOLD` | `50`, `2` | Размер окна и порог модуля z-score |
| `ENABLE_PPROF` | выключено | Значение `1` включает профиль по адресу `127.0.0.1:6060` |
| `DISABLE_REDIS_CACHE` | выключено | Значение `1` отключает Redis для контролируемого сравнения приёма событий |

`timestamp` передаётся в миллисекундах Unix. Ноль заменяется текущим временем. `cpu` должен быть в диапазоне 0–100, `rps` должен быть неотрицательным. Детектор применяет условие `abs(z) > 2` после заполнения окна из 50 событий. Окно локально для каждого pod’а. Redis в версии 1.2 получает последнюю из накопившихся метрик при периодической проверке раз в 20 мс и при штатном завершении.

## Развёртывание в Minikube

```bash
bash scripts/vm-setup-minikube.sh
bash scripts/deploy-k8s.sh
curl -i "http://$(minikube -p go-lab ip):30080/health"
curl -i --resolve "stream.local:80:$(minikube -p go-lab ip)" http://stream.local/health
minikube -p go-lab kubectl -- -n stream-analytics get hpa simple-service
```

Скрипт загружает локально собранный образ `simple-service:1.2` в профиль Minikube. Redis ставится из Bitnami Helm-чарта 28.3.16, Go-сервис стартует с двух реплик. HPA использует Metrics Server, диапазон 2–5 реплик и 70% CPU от запроса ресурсов. `MINIKUBE_PROFILE` позволяет выбрать другое имя профиля для обоих скриптов.

## Мониторинг

```bash
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm repo add grafana-community https://grafana-community.github.io/helm-charts
helm repo update
helm --kube-context go-lab upgrade --install prometheus \
  prometheus-community/prometheus --version 31.0.2 \
  -n monitoring --create-namespace \
  --set prometheus-node-exporter.enabled=false \
  --set prometheus-pushgateway.enabled=false \
  -f deploy/prometheus-alert-values.yaml --wait --timeout 5m
helm --kube-context go-lab upgrade --install grafana \
  grafana-community/grafana --version 14.6.1 \
  -n monitoring -f deploy/grafana-values.yaml --wait --timeout 5m
```

Для доступа к интерфейсам запускайте команды в отдельных терминалах:

```bash
minikube -p go-lab kubectl -- -n monitoring port-forward svc/prometheus-server 19090:80
minikube -p go-lab kubectl -- -n monitoring port-forward svc/prometheus-alertmanager 19093:9093
minikube -p go-lab kubectl -- -n monitoring port-forward svc/grafana 13001:80
```

Логин Grafana — `admin`. Пароль можно прочитать из Secret:

```bash
minikube -p go-lab kubectl -- -n monitoring get secret grafana \
  -o jsonpath='{.data.admin-password}' | base64 --decode
```

В Grafana импортируйте `deploy/grafana-stream-performance.json` и `deploy/grafana-stream-scaling.json`. Источник данных Prometheus с UID `prometheus` создаёт Helm. Правило `HighAnomalyRate` срабатывает при более пяти аномалиях за минуту. В учебном запуске проверено появление активного алерта в Alertmanager.

## Воспроизведение тестов

Locust 2.46.0 для пятиминутного прогона и наблюдения за HPA:

```bash
python3 -m venv .venv-load
.venv-load/bin/pip install locust==2.46.0
mkdir -p results
.venv-load/bin/locust -f locustfile.py --headless -u 100 -r 100 -t 5m \
  --host "http://$(minikube -p go-lab ip):30080" \
  --csv results/repro-locust-500 --only-summary
```

В отдельном терминале запустите `minikube -p go-lab kubectl -- -n stream-analytics get hpa simple-service --watch`. Для локального минутного теста оставьте сервис на 18083 и выполните:

```bash
mkdir -p .bin results
GOBIN="$PWD/.bin" go install github.com/tsenart/vegeta/v12@v12.13.0
printf 'POST http://127.0.0.1:18083/api/v1/metrics\n' |
  .bin/vegeta attack -header='Content-Type: application/json' \
    -body=results/vegeta-payload.json -rate=1050/s -duration=1m \
    -timeout=5s -max-workers=400 -output=results/repro-local.bin
.bin/vegeta report results/repro-local.bin
```

Для профилирования при запуске сервиса задайте `ENABLE_PPROF=1`. Во время нагрузки выполните:

```bash
curl -fsS 'http://127.0.0.1:6060/debug/pprof/profile?seconds=20' \
  -o results/repro-cpu.pprof
go tool pprof -top -nodecount=15 results/repro-cpu.pprof
```

Для сравнения cache-on / cache-off запустите один и тот же Go-бинарник по очереди с `DISABLE_REDIS_CACHE=0` и `DISABLE_REDIS_CACHE=1`. Отправляйте 500 RPS по 30 секунд на один и тот же endpoint приёма. В сохранённом прогоне p95 составил 15,494 мс с кэшем и 13,465 мс без кэша. Этот сценарий измеряет приём HTTP-запроса. Для чтения последней метрики предусмотрен отдельный endpoint.

## Что находится в репозитории

- `main.go` и `internal/` — HTTP API, конвейер, статистические методы, Redis и счётчики.
- `k8s/` — namespace, Deployment, ConfigMap, Service, Ingress и HPA.
- `deploy/` — настройки Helm, правила алерта и JSON двух дашбордов.
- `scripts/` — подготовка профиля, развёртывание и вспомогательный сценарий ApacheBench.
- `results/` — текстовые и CSV-результаты, журнал HPA и CPU-профиль. Исходные бинарные выгрузки Vegeta остаются на ВМ.
