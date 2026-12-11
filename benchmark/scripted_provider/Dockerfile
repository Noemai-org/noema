# Build context: benchmark/scripted_provider/ only. A test double for the `bench` profile (A1014). No product image holds this code.
FROM python:3.13.16-slim-bookworm@sha256:a1165e272e578941b84abc79e4ab38a0305cd12803a5c4247979ac7655f4d641
LABEL noema.service="scripted-provider" noema.profile="bench"
ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1
WORKDIR /app
COPY . ./scripted_provider
RUN useradd --system --uid 10003 scripted
USER scripted
EXPOSE 8090
ENTRYPOINT ["python", "-m", "scripted_provider"]
