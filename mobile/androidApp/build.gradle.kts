import java.net.URI
import java.nio.file.Files
import java.util.Properties
import org.gradle.api.file.DirectoryProperty
import org.gradle.api.provider.Property
import org.gradle.api.tasks.Input
import org.gradle.api.tasks.InputDirectory
import org.gradle.api.tasks.Optional
import org.gradle.api.tasks.OutputDirectory
import org.gradle.api.tasks.PathSensitive
import org.gradle.api.tasks.PathSensitivity
import org.gradle.api.tasks.TaskAction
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
    }
    buildTypes {
        release {
            optimization {
                enable = true
            }
        }
    }
    buildFeatures.compose = true
    lint {
        checkDependencies = true
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}

abstract class GeneratePilotAssets : DefaultTask() {
    @get:Input
    abstract val apiOrigin: Property<String>

    @get:Input
    abstract val mapStyle: Property<String>

    @get:InputDirectory @get:Optional @get:PathSensitive(PathSensitivity.RELATIVE)
    abstract val policyDirectory: DirectoryProperty

    @get:OutputDirectory
    abstract val outputDirectory: DirectoryProperty

    @TaskAction
    fun generate() {
        val origin = apiOrigin.get()
        val uri = runCatching { URI(origin) }.getOrNull()
        val host = uri?.host
        val dns = Regex("(?i)([a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\\.)+[a-z]{2,63}")
        require(uri?.scheme == "https" && host != null && host.length <= 253 && dns.matches(host) &&
            !host.endsWith(".localhost", ignoreCase = true) && uri.userInfo == null &&
            uri.port in -1..65535 && uri.port != 0 &&
            uri.rawAuthority == host + if (uri.port == -1) "" else ":${uri.port}"
        ) { "Set animalSosPilotApiOrigin to an HTTPS DNS origin without credentials." }
        check(uri.rawPath.isEmpty() && uri.rawQuery == null && uri.rawFragment == null) {
            "Set animalSosPilotApiOrigin without a path, trailing slash, query or fragment."
        }
        val canonicalOrigin = "https://${host.lowercase()}" + if (uri.port == -1 || uri.port == 443) "" else ":${uri.port}"

        // Only the isolated emulator ingress may opt into an intercepted, keyless style.
        val style = mapStyle.get()
        val mapTiler = Regex("""https://api\.maptiler\.com/maps/[A-Za-z0-9_-]+/style\.json\?key=[A-Za-z0-9_-]+""")
        if (canonicalOrigin == "https://api.animalsos.test:18443") {
            require(style == "rehearsal") { "Use animalSosPilotMapStyle=rehearsal for the isolated emulator." }
        } else {
            require(mapTiler.matches(style)) {
                "Set animalSosPilotMapStyle to an HTTPS MapTiler style URL with a public client key."
            }
        }

        val directory = policyDirectory.orNull?.asFile
            ?: throw GradleException("Set animalSosPilotPolicyDir to the approved policy directory.")
        val versions = Properties().apply { directory.resolve("versions.properties").reader(Charsets.UTF_8).use(::load) }
        val keys = listOf("terms", "privacy", "communityRules")
        require(versions.stringPropertyNames() == keys.toSet()) {
            "versions.properties must contain terms, privacy and communityRules."
        }
        val revision = Regex("[A-Za-z0-9][A-Za-z0-9._-]{0,79}")
        keys.forEach { key ->
            val value = versions.getProperty(key)
            require(revision.matches(value) &&
                listOf("demo", "draft").none { value.startsWith(it, ignoreCase = true) }
            ) { "Invalid release revision for $key." }
        }
        val languages = listOf("en", "bg", "uk", "ru")
        val documents = listOf("terms.txt", "privacy.txt", "community-rules.txt")
        val output = outputDirectory.get().asFile
        output.deleteRecursively()
        val pilot = output.resolve("pilot").apply { mkdirs() }
        for (language in languages) for (name in documents) {
            val relative = "$language/$name"
            val file = directory.resolve(relative).toPath()
            require(Files.isRegularFile(file) && Files.size(file) in 1..96_000) { "Missing or oversized policy $relative." }
            val contents = Files.readString(file)
            require(contents.isNotBlank() && "{{" !in contents && "}}" !in contents &&
                contents.none { it.isISOControl() && it !in "\t\r\n" }
            ) { "Unresolved placeholders or invalid text in $relative." }
            pilot.resolve(relative).apply { parentFile.mkdirs() }.writeText(contents)
        }
        pilot.resolve("configuration.properties").writeText(
            "apiOrigin=$canonicalOrigin\nmapStyle=$style\n" + keys.joinToString("") { "$it=${versions.getProperty(it)}\n" },
        )
    }
}

val pilotAssets = tasks.register<GeneratePilotAssets>("generateReleasePilotAssets") {
    apiOrigin.set(providers.gradleProperty("animalSosPilotApiOrigin").orElse(""))
    mapStyle.set(providers.gradleProperty("animalSosPilotMapStyle").orElse(""))
    policyDirectory.set(layout.dir(providers.gradleProperty("animalSosPilotPolicyDir").map { rootProject.file(it) }))
    outputDirectory.set(layout.buildDirectory.dir("generated/animal-sos-pilot/assets"))
}

androidComponents.onVariants(androidComponents.selector().withBuildType("release")) { variant ->
    variant.sources.assets?.addGeneratedSourceDirectory(pilotAssets, GeneratePilotAssets::outputDirectory)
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
