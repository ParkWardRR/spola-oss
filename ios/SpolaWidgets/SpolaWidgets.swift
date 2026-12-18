import WidgetKit
import SwiftUI

@main
struct SpolaWidgetBundle: WidgetBundle {
    var body: some Widget {
        RecentLinksWidget()
        QuickCreateWidget()
    }
}
