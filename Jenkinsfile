pipeline {
    agent { label 'docker-linux' }

    options {
        ansiColor('xterm')
        timestamps()
        timeout(time: 60, unit: 'MINUTES')
        disableConcurrentBuilds(abortPrevious: false)
        buildDiscarder(logRotator(numToKeepStr: '30'))
        skipDefaultCheckout(true)
    }

    parameters {
        choice(name: 'TARGET_ENV', choices: ['none', 'staging', 'production'], description: 'none 仅执行验证和构建')
        booleanParam(name: 'APPLY_MIGRATIONS', defaultValue: true, description: '部署前执行 PostgreSQL 和 ClickHouse 向上迁移')
    }

    stages {
        stage('Checkout') {
            steps {
                checkout scm
                script {
                    env.IMAGE_TAG = sh(script: 'git rev-parse --short=12 HEAD', returnStdout: true).trim()
                }
            }
        }

        stage('Preflight') {
            steps {
                sh '''
                    set -eu
                    test -f Makefile
                    test -f deploy/compose.prod.yml
                    test -f backend/build/control-api.Dockerfile
                    test -f backend/build/traffic-gateway.Dockerfile
                    test -f backend/build/event-worker.Dockerfile
                    test -f backend/build/migrator.Dockerfile
                    test -f backend/build/backup-worker.Dockerfile
                    test -f frontend/admin-web/Dockerfile
                    test -n "$FLOWX_REGISTRY"
                    make ci-check
                '''
            }
        }

        stage('Test') {
            steps {
                sh 'make ci-test'
            }
        }

        stage('Browser Test') {
            steps {
                sh '''
                    set -eu
                    docker compose --env-file .env.example -f deploy/compose.dev.yml up -d
                    docker run --rm --network host -v "$PWD/frontend/admin-web:/src" -w /src \
                      -e FLOWX_E2E_BASE_URL=http://127.0.0.1:8080 \
                      mcr.microsoft.com/playwright:v1.62.1-noble sh -c "corepack enable && pnpm install --frozen-lockfile && pnpm test:e2e"
                '''
            }
        }

        stage('Build Images') {
            steps {
                sh '''
                    set -eu
                    docker build --pull -f backend/build/control-api.Dockerfile -t "$FLOWX_REGISTRY/control-api:$IMAGE_TAG" .
                    docker build --pull -f backend/build/traffic-gateway.Dockerfile -t "$FLOWX_REGISTRY/traffic-gateway:$IMAGE_TAG" .
                    docker build --pull -f backend/build/event-worker.Dockerfile -t "$FLOWX_REGISTRY/event-worker:$IMAGE_TAG" .
                    docker build --pull -f backend/build/migrator.Dockerfile -t "$FLOWX_REGISTRY/migrator:$IMAGE_TAG" .
                    docker build --pull -f backend/build/backup-worker.Dockerfile -t "$FLOWX_REGISTRY/backup-worker:$IMAGE_TAG" .
                    docker build --pull -f frontend/admin-web/Dockerfile -t "$FLOWX_REGISTRY/admin-web:$IMAGE_TAG" frontend/admin-web
                '''
            }
        }

        stage('Push Images') {
            when { expression { params.TARGET_ENV != 'none' } }
            steps {
                withCredentials([usernamePassword(credentialsId: 'flowx-registry', usernameVariable: 'REGISTRY_USER', passwordVariable: 'REGISTRY_PASSWORD')]) {
                    sh '''
                        set +x
                        printf '%s' "$REGISTRY_PASSWORD" | docker login "${FLOWX_REGISTRY%%/*}" --username "$REGISTRY_USER" --password-stdin
                        docker push "$FLOWX_REGISTRY/control-api:$IMAGE_TAG"
                        docker push "$FLOWX_REGISTRY/traffic-gateway:$IMAGE_TAG"
                        docker push "$FLOWX_REGISTRY/event-worker:$IMAGE_TAG"
                        docker push "$FLOWX_REGISTRY/migrator:$IMAGE_TAG"
                        docker push "$FLOWX_REGISTRY/backup-worker:$IMAGE_TAG"
                        docker push "$FLOWX_REGISTRY/admin-web:$IMAGE_TAG"
                        docker logout "${FLOWX_REGISTRY%%/*}"
                    '''
                }
            }
        }

        stage('Production Approval') {
            when { expression { params.TARGET_ENV == 'production' } }
            steps {
                input message: "部署 ${env.IMAGE_TAG} 到 production？数据库迁移必须向后兼容且备份检查通过。", ok: '批准部署', submitter: 'flowx-production-approvers'
            }
        }

        stage('Deploy') {
            when { expression { params.TARGET_ENV != 'none' } }
            steps {
                script {
                    String host = params.TARGET_ENV == 'production' ? env.FLOWX_PRODUCTION_HOST : env.FLOWX_STAGING_HOST
                    String credentialId = params.TARGET_ENV == 'production' ? 'flowx-production-deploy' : 'flowx-staging-deploy'
                    if (!host) {
                        error("Jenkins 未配置 FLOWX_${params.TARGET_ENV.toUpperCase()}_HOST")
                    }

                    sshagent(credentials: [credentialId]) {
                        withEnv(["DEPLOY_HOST=${host}", "RUN_MIGRATIONS=${params.APPLY_MIGRATIONS ? '1' : '0'}"]) {
                            sh '''
                                set -eu
                                tar -czf "flowx-deploy-$IMAGE_TAG.tar.gz" deploy/compose.prod.yml deploy/nginx/prod.conf deploy/observability/prometheus.yml deploy/release.sh deploy/tests/smoke.sh
                                ssh -o BatchMode=yes -o StrictHostKeyChecking=yes "$DEPLOY_HOST" \
                                  "mkdir -p /opt/flowx/releases/$IMAGE_TAG"
                                scp -o BatchMode=yes -o StrictHostKeyChecking=yes "flowx-deploy-$IMAGE_TAG.tar.gz" \
                                  "$DEPLOY_HOST:/opt/flowx/releases/$IMAGE_TAG/"
                                ssh -o BatchMode=yes -o StrictHostKeyChecking=yes "$DEPLOY_HOST" \
                                  "cd /opt/flowx/releases/$IMAGE_TAG && tar -xzf flowx-deploy-$IMAGE_TAG.tar.gz && chmod 0750 deploy/release.sh && FLOWX_IMAGE_TAG='$IMAGE_TAG' FLOWX_REGISTRY='$FLOWX_REGISTRY' RUN_MIGRATIONS='$RUN_MIGRATIONS' ./deploy/release.sh && ln -sfn /opt/flowx/releases/$IMAGE_TAG /opt/flowx/current"
                            '''
                        }
                    }
                }
            }
        }

        stage('Smoke Test') {
            when { expression { params.TARGET_ENV != 'none' } }
            steps {
                script {
                    String baseUrl = params.TARGET_ENV == 'production' ? env.FLOWX_PRODUCTION_URL : env.FLOWX_STAGING_URL
                    if (!baseUrl) {
                        error("Jenkins 未配置 FLOWX_${params.TARGET_ENV.toUpperCase()}_URL")
                    }
                    withEnv(["FLOWX_SMOKE_BASE_URL=${baseUrl}"]) {
                        sh 'make smoke-test'
                    }
                }
            }
        }
    }

    post {
        always {
            deleteDir()
        }
    }
}
