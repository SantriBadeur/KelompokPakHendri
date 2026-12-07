FROM apache/airflow:2.10.4-python3.11

USER airflow
COPY transform/requirements.txt /tmp/transform-requirements.txt
RUN pip install --no-cache-dir -r /tmp/transform-requirements.txt

# DAG, transform, dan checks di-mount oleh docker compose agar mudah diubah.
