import java.util.Properties

plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.plugin.compose")
}

// Versão única do projeto: o arquivo VERSION na raiz (o mesmo do Makefile).
val tossboxVersion = rootProject.file("../VERSION").readText().trim()

// versionCode = (MAIOR*10000 + MENOR*100 + CORREÇÃO) * 10 + N, com N de 0 a 9
// contando as publicações da mesma versão (alpha, beta, final, recompilação).
// Ex.: 0.4.0-alpha = 4000; uma 0.4.0 final depois dela = 4001; 0.5.0-alpha = 5000.
// Sempre crescente (o 401 dos testes de 0.4.0-alpha fica abaixo). Fica escrito
// por extenso porque o F-Droid lê este número aqui (UpdateCheckData).
val tossboxVersionCode = 4000
run {
    val (maior, menor, correcao) = tossboxVersion.substringBefore("-").split(".").map { it.toInt() }
    val base = (maior * 10000 + menor * 100 + correcao) * 10
    check(tossboxVersionCode in base..base + 9) {
        "versionCode $tossboxVersionCode não confere com VERSION $tossboxVersion (esperado $base a ${base + 9})"
    }
}

// Chave de assinatura: fora do repositório. Sem ela, o APK de release sai sem
// assinatura (app-release-unsigned.apk), como o F-Droid espera; para testar no
// aparelho sem a chave, use ./gradlew :app:installDebug. Formato do arquivo: storeFile, storePassword, keyAlias, keyPassword.
val keyProps = Properties().apply {
    val path = System.getenv("TOSSBOX_KEYSTORE_PROPERTIES")
        ?: rootProject.file("../.ferramentas/keystore/keystore.properties").path
    val f = file(path)
    if (f.isFile) f.inputStream().use { load(it) }
}

android {
    namespace = "io.github.tossbox_app.tossbox"
    // Fixo para a compilação ser reproduzível (o mesmo de android/versoes.env).
    ndkVersion = "29.0.14206865"
    compileSdk {
        version = release(37) { minorApiLevel = 2 }
    }

    defaultConfig {
        applicationId = "io.github.tossbox_app.tossbox"
        minSdk = 26
        targetSdk = 37
        versionCode = tossboxVersionCode
        versionName = tossboxVersion
        // As mesmas arquiteturas do núcleo Go (scripts/android.sh).
        ndk { abiFilters += listOf("arm64-v8a", "armeabi-v7a", "x86_64") }
    }

    signingConfigs {
        if (keyProps.getProperty("storeFile") != null) {
            create("release") {
                storeFile = file(keyProps.getProperty("storeFile"))
                storePassword = keyProps.getProperty("storePassword")
                keyAlias = keyProps.getProperty("keyAlias")
                keyPassword = keyProps.getProperty("keyPassword")
            }
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            signingConfig = signingConfigs.findByName("release")
            // Reprodutível: sem o commit do Git dentro do APK.
            vcsInfo.include = false
        }
    }

    buildFeatures {
        compose = true
        buildConfig = true
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    packaging {
        jniLibs.useLegacyPackaging = false
    }

    // Reprodutível: sem metadados de dependências (o F-Droid pede).
    dependenciesInfo {
        includeInApk = false
        includeInBundle = false
    }

    testOptions {
        unitTests.isReturnDefaultValues = true
    }
}

dependencies {
    // Núcleo Go (gomobile bind): android/app/libs/tbcore.aar, gerado por "make android-core".
    implementation(files("libs/tbcore.aar"))

    implementation(platform("androidx.compose:compose-bom:2026.12.00"))
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.material3:material3")
    implementation("androidx.compose.material:material-icons-core:1.7.8")
    implementation("androidx.compose.ui:ui-tooling-preview")
    debugImplementation("androidx.compose.ui:ui-tooling")
    implementation("androidx.activity:activity-compose:1.13.1")
    implementation("androidx.core:core-ktx:1.20.0")
    implementation("androidx.lifecycle:lifecycle-runtime-compose:2.11.1")

    // Leitor de QR sem Google Play Services (Apache 2.0).
    implementation("com.journeyapps:zxing-android-embedded:4.3.0") { isTransitive = false }
    implementation("com.google.zxing:core:3.5.3")

    testImplementation("junit:junit:4.13.2")
    testImplementation("org.json:json:20250517")
}

// Reprodutível: o perfil de inicialização (baseline.prof) pode sair diferente
// a cada compilação; o F-Droid recomenda desligar a geração.
tasks.configureEach {
    if (name.contains("ArtProfile")) enabled = false
}
