import java.util.Properties
import org.jetbrains.kotlin.gradle.dsl.JvmTarget

plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.compose)
}

// module/module.prop is the single source of truth for both the module and the
// bundled controller: versionName mirrors module version (without the leading
// "v") and versionCode mirrors module versionCode.
val modulePropFile = rootProject.projectDir.parentFile.resolve("module/module.prop")
val moduleProps: Map<String, String> = modulePropFile.readLines(Charsets.UTF_8)
    .map { it.trim() }
    .filter { it.isNotEmpty() && !it.startsWith("#") && it.contains('=') }
    .associate { it.substringBefore('=').trim() to it.substringAfter('=').trim() }
val moduleVersionName: String = moduleProps["version"]?.removePrefix("v")
    ?: throw GradleException("module/module.prop is missing version: $modulePropFile")
val moduleVersionCode: Int = moduleProps["versionCode"]?.toIntOrNull()
    ?: throw GradleException("module/module.prop is missing numeric versionCode: $modulePropFile")

// Official Release signing. Environment variables override an untracked
// controller/keystore.properties; secrets never belong in this file or git.
val releaseSigningPropertiesFile = rootProject.file("keystore.properties")
val releaseSigningProperties = Properties().apply {
    if (releaseSigningPropertiesFile.isFile) {
        releaseSigningPropertiesFile.inputStream().use { load(it) }
    }
}
fun releaseSigningValue(envName: String, propertyName: String): String? =
    providers.environmentVariable(envName).orNull?.takeIf { it.isNotBlank() }
        ?: releaseSigningProperties.getProperty(propertyName)?.takeIf { it.isNotBlank() }

val releaseStoreFileValue = releaseSigningValue("MIOBPF_RELEASE_STORE_FILE", "storeFile")
val releaseStorePasswordValue = releaseSigningValue("MIOBPF_RELEASE_STORE_PASSWORD", "storePassword")
val releaseKeyAliasValue = releaseSigningValue("MIOBPF_RELEASE_KEY_ALIAS", "keyAlias")
val releaseKeyPasswordValue = releaseSigningValue("MIOBPF_RELEASE_KEY_PASSWORD", "keyPassword")
val missingReleaseSigning = buildList {
    if (releaseStoreFileValue == null) add("MIOBPF_RELEASE_STORE_FILE / storeFile")
    if (releaseStorePasswordValue == null) add("MIOBPF_RELEASE_STORE_PASSWORD / storePassword")
    if (releaseKeyAliasValue == null) add("MIOBPF_RELEASE_KEY_ALIAS / keyAlias")
    if (releaseKeyPasswordValue == null) add("MIOBPF_RELEASE_KEY_PASSWORD / keyPassword")
}

android {
    namespace = "com.miobpf.manager"
    compileSdk = 37

    defaultConfig {
        applicationId = "com.miobpf.manager"
        minSdk = 30
        targetSdk = 37
        versionCode = moduleVersionCode
        versionName = moduleVersionName
        ndk {
            abiFilters.clear()
            abiFilters += "arm64-v8a"
        }
    }

    if (missingReleaseSigning.isEmpty()) {
        signingConfigs.create("release") {
            storeFile = rootProject.file(releaseStoreFileValue!!)
            storePassword = releaseStorePasswordValue
            keyAlias = releaseKeyAliasValue
            keyPassword = releaseKeyPasswordValue
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(
                getDefaultProguardFile("proguard-android-optimize.txt"),
                "proguard-rules.pro",
            )
            signingConfig = if (missingReleaseSigning.isEmpty()) signingConfigs.getByName("release") else null
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    buildFeatures {
        compose = true
        buildConfig = true
    }

    packaging {
        resources {
            excludes += "META-INF/**"
            excludes += "kotlin/**"
            excludes += "**/DebugProbesKt.bin"
        }
    }

    lint {
        abortOnError = true
        checkReleaseBuilds = true
    }
}

// Fail closed before any release packaging task runs. Unit tests, debug builds
// and lint model/analysis do not need the release key.
gradle.taskGraph.whenReady {
    val needsReleaseSigning = allTasks.any { task ->
        task.project == project && task.name in setOf(
            "packageRelease",
            "bundleRelease",
            "signRelease",
            "signReleaseBundle",
        )
    }
    if (needsReleaseSigning && missingReleaseSigning.isNotEmpty()) {
        throw GradleException(
            "Official Release signing is not configured (missing: ${missingReleaseSigning.joinToString(", ")}). " +
                "Set the MIOBPF_RELEASE_* environment variables or create an untracked controller/keystore.properties. " +
                "Release builds never fall back to debug signing."
        )
    }
}

kotlin {
    compilerOptions {
        jvmTarget.set(JvmTarget.JVM_17)
    }
}

dependencies {
    implementation(libs.androidx.core.ktx)
    implementation(libs.androidx.activity.compose)
    implementation(libs.androidx.lifecycle.runtime.compose)
    implementation(libs.androidx.lifecycle.viewmodel.compose)
    implementation(platform(libs.androidx.compose.bom))
    implementation(libs.androidx.compose.ui)
    implementation(libs.androidx.compose.ui.graphics)
    implementation(libs.androidx.compose.material.icons.extended)
    implementation(libs.androidx.navigationevent.compose)

    implementation(libs.miuix.ui)
    implementation(libs.miuix.icons)
    implementation(libs.miuix.preference)
    implementation(libs.miuix.blur)
    implementation(libs.miuix.squircle)

    testImplementation("junit:junit:4.13.2")
}
