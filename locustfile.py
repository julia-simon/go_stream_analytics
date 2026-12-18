"""Locust: 500 RPS 5 min для HPA (ТЗ). Для 1000 RPS увеличьте users/spawn."""
from locust import FastHttpUser, task, constant_throughput
import random
import time


class MetricUser(FastHttpUser):
    wait_time = constant_throughput(5)

    @task
    def ingest(self):
        self.client.post(
            "/api/v1/metrics",
            json={
                "timestamp": int(time.time() * 1000),
                "cpu": random.uniform(10, 80),
                "rps": random.gauss(120, 8),
            },
            name="ingest",
            headers={"Host": "stream.local"},
        )