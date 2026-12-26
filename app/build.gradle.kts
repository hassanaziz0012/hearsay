import java.util.Properties

plugins {
    id("com.android.application")
}

// Release signing comes from keystore.properties (local, not in git) or, on CI, from the
// HEARSAY_KEYSTORE* environment variables. Without either, the release build is unsigned.
val keystoreProps = Properties().apply {
    rootProject.file("keystore.properties").takeIf { it.exists() }?.inputStream()?.use(::load)
}
fun signingValue(prop: String, env: String): String? =
    keystoreProps.getProperty(prop) ?: System.getenv(env)

android {
    namespace = "me.hassandev.hearsay"
    compileSdk {
        version = release(37)
    }

    defaultConfig {
        applicationId = "me.hassandev.hearsay"
        minSdk = 34
        targetSdk = 37
        versionCode = 3
        versionName = "0.4.0"
    }

    signingConfigs {
        create("release") {
            signingValue("storeFile", "HEARSAY_KEYSTORE")?.let { storeFile = file(it) }
            storePassword = signingValue("storePassword", "HEARSAY_KEYSTORE_PASSWORD")
            keyAlias = signingValue("keyAlias", "HEARSAY_KEY_ALIAS")
            keyPassword = signingValue("keyPassword", "HEARSAY_KEY_PASSWORD")
        }
    }

    buildTypes {
        release {
            isDebuggable = false
            signingConfigs.getByName("release").takeIf { it.storeFile != null }
                ?.let { signingConfig = it }
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    testOptions {
        unitTests.isIncludeAndroidResources = true
    }
}

// For scripts/screenshot.sh only; the app itself uses no AndroidX.
dependencies {
    testImplementation("junit:junit:4.13.2")
    testImplementation("org.robolectric:robolectric:4.16")
    testImplementation("androidx.test:core:1.7.0")
}

// Robolectric downloads its android-all jar from Maven Central, which rate-limits cloud IPs (429).
tasks.withType<Test>().configureEach {
    systemProperty(
        "robolectric.dependency.repo.url",
        "https://maven-central.storage-download.googleapis.com/maven2/",
    )
    systemProperty("robolectric.dependency.repo.id", "central-mirror")
}
