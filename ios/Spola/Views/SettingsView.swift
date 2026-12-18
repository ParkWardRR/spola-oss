import SwiftUI

struct SettingsView: View {
    @Environment(SpolaClient.self) private var client
    let authManager: AuthManager
    @State private var serverEndpoint = ""
    @State private var responseTime: TimeInterval?
    @State private var showSignOutAlert = false

    var body: some View {
        List {
            Section("Server") {
                LabeledContent("Endpoint") {
                    HStack(spacing: 6) {
                        if serverEndpoint.contains("ts.net") {
                            Image(systemName: "lock.shield.fill")
                                .foregroundStyle(.green)
                                .font(.caption)
                        }
                        Text(serverEndpoint.isEmpty ? "Detecting…" : serverEndpoint)
                            .font(.caption)
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                    }
                }

                if let ms = responseTime {
                    LabeledContent("Response Time") {
                        Text("\(Int(ms))ms")
                            .font(.system(.caption, design: .monospaced))
                            .foregroundStyle(ms < 200 ? .green : ms < 1000 ? .orange : .red)
                    }
                }

                Button("Test Connection") {
                    Task { await testConnection() }
                }
            }

            Section("Authentication") {
                if let auth = authManager.authState, auth.authenticated {
                    LabeledContent("User") {
                        Text(auth.user)
                            .font(.subheadline)
                    }

                    LabeledContent("Method") {
                        HStack(spacing: 4) {
                            Image(systemName: auth.viaTailnet ? "network" : "person.badge.key.fill")
                                .font(.caption)
                            Text(auth.method.isEmpty ? "unknown" : auth.method)
                                .font(.subheadline)
                        }
                    }

                    if auth.passkeys > 0 {
                        LabeledContent("Passkeys") {
                            Text("\(auth.passkeys)")
                        }
                    }

                    Button("Sign Out", role: .destructive) {
                        showSignOutAlert = true
                    }
                } else {
                    Button {
                        Task { await authManager.signIn() }
                    } label: {
                        Label("Sign in with Passkey", systemImage: "person.badge.key.fill")
                    }
                }
            }

            Section("App") {
                LabeledContent("Version") {
                    Text(Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String ?? "—")
                }
                LabeledContent("Build") {
                    Text(Bundle.main.infoDictionary?["CFBundleVersion"] as? String ?? "—")
                }

                if !serverEndpoint.isEmpty, let url = URL(string: serverEndpoint) {
                    SwiftUI.Link(destination: url) {
                        HStack {
                            Text("Open Web Dashboard")
                            Spacer()
                            Image(systemName: "safari")
                                .foregroundStyle(.secondary)
                        }
                    }
                }
            }

            Section {
                Button("Clear Cached Data") {
                    clearCache()
                }
            } footer: {
                Text("Removes locally cached links and files. Data on the server is not affected.")
            }
        }
        .navigationTitle("Settings")
        .alert("Sign Out", isPresented: $showSignOutAlert) {
            Button("Cancel", role: .cancel) {}
            Button("Sign Out", role: .destructive) {
                Task { await authManager.signOut() }
            }
        } message: {
            Text("You'll need to sign in again to manage links.")
        }
        .task {
            serverEndpoint = client.baseURL
        }
    }

    private func testConnection() async {
        let start = CFAbsoluteTimeGetCurrent()
        do {
            _ = try await client.fetchAuth()
            responseTime = (CFAbsoluteTimeGetCurrent() - start) * 1000
            serverEndpoint = client.baseURL
        } catch {}
    }

    private func clearCache() {
        let defaults = UserDefaults(suiteName: "group.casa.alpina.spola")
        defaults?.removeObject(forKey: "cachedLinks")
        defaults?.removeObject(forKey: "cachedFiles")
        UINotificationFeedbackGenerator().notificationOccurred(.success)
    }
}
