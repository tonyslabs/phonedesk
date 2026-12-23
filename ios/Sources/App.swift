import SwiftUI
import UIKit

@main
struct PhoneDeskApp: App {
    @Environment(\.scenePhase) private var scenePhase
    @StateObject private var link = Link()

    var body: some Scene {
        WindowGroup {
            PanelView(link: link)
                .ignoresSafeArea()
                .background(Color.black)
                .statusBarHidden()
                .persistentSystemOverlays(.hidden)
        }
        .onChange(of: scenePhase, initial: true) { _, phase in
            // La pantalla no se apaga y el puerto se reabre al volver del segundo plano.
            UIApplication.shared.isIdleTimerDisabled = phase == .active
            if phase == .active { link.start() }
            if phase == .background { link.stop() }
        }
    }
}
