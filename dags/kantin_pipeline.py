"""DAG utama: bronze -> silver -> DQ -> gold -> ML, idempoten dan terjadwal."""
from datetime import datetime, timedelta

from airflow import DAG
from airflow.operators.python import PythonOperator

from transform.dq import run_dq
from transform.gold import run_gold
from transform.lake import Lake
from transform.ml import run_ml
from transform.silver import run_silver


def task_silver():
    print("SILVER", run_silver(Lake.from_env()))


def task_dq():
    report = run_dq(Lake.from_env())
    print("DQ PASSED", report["counts"])
    for r in report["results"]:
        print(f"  [{'PASS' if r['passed'] else 'FAIL'}] {r['name']}: {r['detail']}")


def task_gold():
    print("GOLD", run_gold(Lake.from_env()))


def task_ml():
    print("ML anomaly rows", run_ml(Lake.from_env()))


default_args = {
    "owner": "kelompok10",
    "retries": 1,
    "retry_delay": timedelta(minutes=1),
    "email_on_failure": False,
}

with DAG(
    dag_id="kantin_medallion",
    description="Kantin Kampus: NATS -> bronze -> silver -> DQ -> gold -> ML",
    default_args=default_args,
    start_date=datetime(2025, 11, 1),
    schedule="*/5 * * * *",
    catchup=False,
    max_active_runs=1,
    tags=["uts", "medallion", "kantin"],
) as dag:
    silver = PythonOperator(task_id="bronze_to_silver", python_callable=task_silver)
    dq = PythonOperator(task_id="data_quality", python_callable=task_dq)
    gold = PythonOperator(task_id="build_gold", python_callable=task_gold)
    ml = PythonOperator(task_id="ml_anomaly", python_callable=task_ml)

    silver >> dq >> gold >> ml
