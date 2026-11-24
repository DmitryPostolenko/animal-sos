import org.gradle.api.artifacts.result.UnresolvedDependencyResult

plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.compose.compiler)
}

android {
    namespace = "dev.animalsos.spike"
    compileSdk {
        version = release(37) { minorApiLevel = 0 }
    }
    defaultConfig {
        applicationId = "dev.animalsos.spike"
        minSdk = 28
        targetSdk = 36
        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
        versionCode = 1
        versionName = "0.1.0-dev"
        buildConfigField("boolean", "LOCAL_AUTH", "false")
    }
    buildFeatures.compose = true
    buildFeatures.buildConfig = true
    buildTypes.named("debug") {
        buildConfigField("boolean", "LOCAL_AUTH", "true")
    }
    lint {
        baseline = file("lint-baseline.xml")
        checkDependencies = true
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}

// Keep the shipped Android dependency graphs reproducible and available to CI scanning.
dependencyLocking {
    lockMode.set(LockMode.STRICT)
}

val checkAndroidRuntimeLocks by tasks.registering {
    group = "verification"
    description = "Verify all Android runtime classpaths against the Gradle lockfile."
    notCompatibleWithConfigurationCache("Resolves Android variant dependency graphs at execution time.")
}

androidComponents {
    onVariants { variant ->
        val runtime = variant.runtimeConfiguration
        runtime.resolutionStrategy.activateDependencyLocking()
        checkAndroidRuntimeLocks.configure {
            doLast {
                val failure = runtime.incoming.resolutionResult.allDependencies
                    .filterIsInstance<UnresolvedDependencyResult>()
                    .firstOrNull()
                if (failure != null) {
                    throw GradleException("Could not verify ${runtime.name} against the Gradle lockfile.", failure.failure)
                }
            }
        }
    }
}

dependencies {
    androidTestImplementation(libs.androidx.compose.ui.test)
    androidTestImplementation(libs.androidx.test.runner)
    implementation(project(":composeApp"))
    implementation(libs.androidx.activity.compose)
    implementation(libs.compose.runtime)
    implementation(platform(libs.firebase.bom))
    implementation(libs.firebase.messaging)
    implementation(libs.play.billing)
}
