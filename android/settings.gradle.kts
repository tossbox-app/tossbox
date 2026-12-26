// App Android do Tossbox. Compile com "make android" na raiz do repositório
// (gera o núcleo Go com gomobile e depois o APK). Veja android/README.md.
pluginManagement {
    repositories {
        google()
        mavenCentral()
        gradlePluginPortal()
    }
}

dependencyResolutionManagement {
    repositoriesMode.set(RepositoriesMode.FAIL_ON_PROJECT_REPOS)
    repositories {
        google()
        mavenCentral()
    }
}

rootProject.name = "Tossbox"
include(":app")
