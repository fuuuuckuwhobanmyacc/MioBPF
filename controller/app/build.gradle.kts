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

    buildTypes {
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(
                getDefaultProguardFile("proguard-android-optimize.txt"),
                "proguard-rules.pro",
            )
            signingConfig = signingConfigs.getByName("debug")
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
        abortOnError = false
        checkReleaseBuilds = false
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
