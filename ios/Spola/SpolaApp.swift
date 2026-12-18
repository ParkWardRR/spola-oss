import SwiftUI

@main
struct SpolaApp: App {
    @State private var client = SpolaClient()
    @State private var authManager: AuthManager?
    @State private var showCreate = false
    @State private var clipboardURL: URL?
    @Environment(\.scenePhase) private var scenePhase

    var body: some Scene {
        WindowGroup {
            Group {
                if let authManager, authManager.authState?.authenticated == true {
                    mainTabs
                } else {
                    signInView
                }
            }
            .environment(client)
            .task {
                await client.resolveEndpoint()
                let mgr = AuthManager(client: client)
                authManager = mgr
                await mgr.refresh()
            }
            .onChange(of: scenePhase) { _, phase in
                if phase == .active {
                    Task { await checkClipboard() }
                    Task { await client.resolveEndpoint() }
                    Task { await authManager?.refresh() }
                }
            }
        }
    }

    @ViewBuilder
    private var signInView: some View {
        VStack(spacing: 32) {
            Spacer()

            Image(systemName: "link")
                .font(.system(size: 64))
                .foregroundStyle(Color.accentColor)

            VStack(spacing: 8) {
                Text("spola")
                    .font(.largeTitle.bold())
                Text("Sign in to manage your links")
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
            }

            if let authManager {
                if authManager.isSigningIn {
                    ProgressView("Signing in…")
                } else {
                    Button {
                        Task { await authManager.signIn() }
                    } label: {
                        Label("Sign in with Passkey", systemImage: "person.badge.key.fill")
                            .font(.headline)
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 12)
                    }
                    .buttonStyle(.borderedProminent)
                    .padding(.horizontal, 40)
                }

                if let error = authManager.error {
                    Text(error)
                        .font(.caption)
                        .foregroundStyle(.red)
                        .padding(.horizontal)
                }
            } else {
                ProgressView("Connecting…")
            }

            VStack(spacing: 4) {
                Text(client.baseURL)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                if client.baseURL.contains("ts.net") {
                    Label("Tailnet", systemImage: "lock.shield.fill")
                        .font(.caption2)
                        .foregroundStyle(.green)
                }
            }

            Spacer()
        }
    }

    private var mainTabs: some View {
        TabView {
            NavigationStack {
                LinkListView()
                    .toolbar {
                        ToolbarItem(placement: .primaryAction) {
                            Button {
                                showCreate = true
                            } label: {
                                Image(systemName: "plus")
                            }
                        }
                    }
            }
            .tabItem {
                Label("Links", systemImage: "link")
            }

            NavigationStack {
                FilesView()
            }
            .tabItem {
                Label("Files", systemImage: "doc")
            }

            NavigationStack {
                SettingsView(authManager: authManager!)
            }
            .tabItem {
                Label("Settings", systemImage: "gear")
            }
        }
        .sheet(isPresented: $showCreate) {
            CreateLinkView()
                .environment(client)
        }
        .overlay(alignment: .top) {
            if let url = clipboardURL {
                clipboardBanner(url)
                    .transition(.move(edge: .top).combined(with: .opacity))
                    .padding(.top, 4)
            }
        }
    }

    @ViewBuilder
    private func clipboardBanner(_ url: URL) -> some View {
        HStack(spacing: 10) {
            Image(systemName: "doc.on.clipboard.fill")
                .foregroundStyle(Color.accentColor)

            VStack(alignment: .leading, spacing: 1) {
                Text("Shorten from clipboard?")
                    .font(.subheadline.weight(.medium))
                Text(url.host() ?? url.absoluteString)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
            }

            Spacer()

            Button {
                showCreate = true
                clipboardURL = nil
            } label: {
                Text("Shorten")
                    .font(.subheadline.weight(.semibold))
            }
            .buttonStyle(.borderedProminent)
            .controlSize(.small)

            Button {
                withAnimation { clipboardURL = nil }
            } label: {
                Image(systemName: "xmark")
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 10)
        .background(.ultraThinMaterial, in: RoundedRectangle(cornerRadius: 12))
        .padding(.horizontal)
    }

    private func checkClipboard() async {
        let monitor = ClipboardMonitor()
        await monitor.check()
        if let url = monitor.detectedURL {
            withAnimation { clipboardURL = url }
        }
    }
}
