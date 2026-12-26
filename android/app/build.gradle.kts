import java.util.Properties

plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.plugin.compose")
}

// Versão do app Android (a do núcleo Go fica em internal/core).
val tossboxVersion = "0.4.0-alpha"
val tossboxVersionCode = 401 // MAIOR*10000 + MENOR*100 + CORREÇÃO (+1 numa recompilação da mesma versão de testes)

// Chave de assinatura: fora do repositório. Sem ela, o APK sai com a chave
// de depuração. Formato do arquivo: storeFile, storePassword, keyAlias, keyPassword.
val keyProps = Properties().apply {
    val path = System.getenv("TOSSBOX_KEYSTORE_PROPERTIES")
        ?: rootProject.file("../.ferramentas/keystore/keystore.properties").path
    val f = file(path)
    if (f.isFile) f.inputStream().use { load(it) }
}

android {
    namespace = "io.github.tossbox_app.tossbox"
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
            signingConfig = signingConfigs.findByName("release") ?: signingConfigs.getByName("debug")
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
