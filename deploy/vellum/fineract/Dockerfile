# Vellum Bank's Apache Fineract (ENV-22; A861). Built from the official Apache release source named in pin.json, after verify_pin.py has checked its SHA-512 and its Apache signature. Unmodified: no patch.
# Base images by digest: the same values as pin.json (test_pin.py compares them). Build context: deploy/vellum/fineract. SYNTHETIC use only.
FROM eclipse-temurin:25-jdk@sha256:eb239215d8ac266fa3bee3a79b24274dcfb53ce7e762d24d2147685435b1aaec AS build
RUN apt-get update && apt-get install -y --no-install-recommends gnupg python3 curl ca-certificates && rm -rf /var/lib/apt/lists/*
WORKDIR /src
COPY pin.json verify_pin.py /pin/
RUN python3 -I /pin/verify_pin.py --fetch /src/dl && mkdir /src/fineract && tar -xzf /src/dl/*.tar.gz -C /src/fineract --strip-components=1 \
 && cd /src/fineract && find . -type f -print0 | xargs -0 sha256sum > /src/source.sha256
# The wrapper would download Gradle unchecked. The distribution it names is fetched here, checked against the pin and seeded.
ENV GRADLE_USER_HOME=/src/gradle-home
RUN python3 -I /pin/verify_pin.py --seed-gradle /src/fineract/gradle/wrapper/gradle-wrapper.properties --gradle-home /src/gradle-home
WORKDIR /src/fineract
RUN sh ./gradlew --no-daemon -x test -x cucumber :fineract-provider:bootJar && cp fineract-provider/build/libs/*.jar /fineract.jar
# Every file of the release is still there and byte for byte what the verified tarball held: Fineract is built unmodified. (The build adds files of its own; they are not listed.)
RUN sha256sum --check --quiet --strict /src/source.sha256
FROM eclipse-temurin:25-jre@sha256:9d77fb5aea608a432ba5d27f56955e785b8f7f2f646672f702d1c662d4de556c
RUN useradd --system --uid 10001 --user-group --no-create-home fineract
COPY --from=build /fineract.jar /app/fineract.jar
USER fineract
EXPOSE 8443
ENTRYPOINT ["java", "-jar", "/app/fineract.jar"]
