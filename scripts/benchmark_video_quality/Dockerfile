# CPU-only offline quality benchmark; no production binary or service entrypoint.
FROM python@sha256:158caf0e080e2cd74ef2879ed3c4e697792ee65251c8208b7afb56683c32ea6c AS baseline
ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1 OMP_NUM_THREADS=2 OPENBLAS_NUM_THREADS=2 MKL_NUM_THREADS=2
RUN apt-get update && apt-get install -y --no-install-recommends ffmpeg time \
    && rm -rf /var/lib/apt/lists/*
RUN pip install --no-cache-dir numpy==1.26.4 opencv-contrib-python-headless==4.11.0.86
WORKDIR /tool
ENTRYPOINT ["python", "benchmark.py"]

# Keras 2 retains the archived author's HDF5 topology; inference is isolated/offline.
FROM baseline AS tensorflow
RUN pip install --no-cache-dir tensorflow-cpu==2.15.1 keras==2.15.0 h5py==3.10.0 Pillow==11.3.0
ENV TF_NUM_INTRAOP_THREADS=2 TF_NUM_INTEROP_THREADS=1 TF_ENABLE_ONEDNN_OPTS=0 TF_CPP_MIN_LOG_LEVEL=2 CUDA_VISIBLE_DEVICES=-1

# Both official checkpoints use this runtime; neither image contains weights.
FROM tensorflow AS nima
FROM tensorflow AS musiq

# Keep the existing default BRISQUE image free of the learned-model runtime.
FROM baseline AS brisque
