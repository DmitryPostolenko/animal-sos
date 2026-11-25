@testable import AnimalSOS
import ComposeApp
import ImageIO
import PhotosUI
import UIKit
import UniformTypeIdentifiers
import XCTest

final class PhotoPickerTests: XCTestCase {
    func testHEICBecomesUprightJPEGWithoutSourceMetadata() throws {
        let image = UIGraphicsImageRenderer(size: CGSize(width: 16, height: 8),
                                           format: rendererFormat()).image { ctx in
            UIColor.red.setFill()
            ctx.fill(CGRect(x: 0, y: 0, width: 16, height: 8))
        }
        let sourceData = NSMutableData()
        let dest = try XCTUnwrap(CGImageDestinationCreateWithData(sourceData, UTType.heic.identifier as CFString, 1, nil))
        let metadata: [CFString: Any] = [
            kCGImagePropertyOrientation: 6,
            kCGImagePropertyTIFFDictionary: [kCGImagePropertyTIFFImageDescription: "DEMO metadata"]
        ]
        CGImageDestinationAddImage(dest, try XCTUnwrap(image.cgImage), metadata as CFDictionary)
        XCTAssertTrue(CGImageDestinationFinalize(dest))
        let source = try XCTUnwrap(CGImageSourceCreateWithData(sourceData, nil))
        let jpeg = try XCTUnwrap(IOSPhotoEncoding.jpeg(source: source))
        let result = try XCTUnwrap(CGImageSourceCreateWithData(jpeg as CFData, nil))
        XCTAssertEqual(CGImageSourceGetType(result) as String?, UTType.jpeg.identifier)
        let props = try XCTUnwrap(CGImageSourceCopyPropertiesAtIndex(result, 0, nil) as? [CFString: Any])
        XCTAssertEqual(props[kCGImagePropertyPixelWidth] as? Int, 8)
        XCTAssertEqual(props[kCGImagePropertyPixelHeight] as? Int, 16)
        XCTAssertEqual(props[kCGImagePropertyOrientation] as? Int ?? 1, 1)
        XCTAssertNil((props[kCGImagePropertyTIFFDictionary] as? [CFString: Any])?[kCGImagePropertyTIFFImageDescription])
        XCTAssertNil(props[kCGImagePropertyGPSDictionary])
    }

    @MainActor
    func testPhotoPermissionScopeAndSystemPickerCancellation() async throws {
        XCTAssertNotNil(Bundle.main.object(forInfoDictionaryKey: "NSCameraUsageDescription"))
        XCTAssertNil(Bundle.main.object(forInfoDictionaryKey: "NSPhotoLibraryUsageDescription"))
        XCTAssertNil(Bundle.main.object(forInfoDictionaryKey: "NSPhotoLibraryAddUsageDescription"))
        if !UIApplication.shared.connectedScenes.contains(where: { $0.activationState == .foregroundActive }) {
            let activated = expectation(forNotification: UIScene.didActivateNotification, object: nil)
            await fulfillment(of: [activated], timeout: 10)
        }
        let scene = try XCTUnwrap(UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }
            .first(where: { $0.activationState == .foregroundActive }))
        let previousWindow = scene.keyWindow
        let window = UIWindow(windowScene: scene)
        let host = PickerHost()
        window.rootViewController = host
        window.makeKeyAndVisible()
        defer {
            window.isHidden = true
            previousWindow?.makeKey()
        }
        await fulfillment(of: [host.appeared], timeout: 10)

        let adapter = IOSPhotoPicker()
        adapter.presenter = host
        let done = XCTestExpectation(description: "cancelled selection")
        let callback = Selection { done.fulfill() }
        adapter.pick(source: .library, callback: callback)
        XCTAssertEqual(callback.state, "")
        await fulfillment(of: [host.pickerPresented], timeout: 10)
        let panel = try XCTUnwrap(host.picker)
        panel.delegate?.picker(panel, didFinishPicking: [])
        await fulfillment(of: [done], timeout: 10)
        XCTAssertEqual(callback.state, "cancelled")
        if !UIImagePickerController.isSourceTypeAvailable(.camera) {
            let camera = Selection {}
            adapter.pick(source: .camera, callback: camera)
            XCTAssertEqual(camera.state, "unavailable")
        }
    }

    private final class PickerHost: UIViewController {
        let appeared = XCTestExpectation(description: "test window is visible")
        let pickerPresented = XCTestExpectation(description: "system picker finished presenting")
        private(set) weak var picker: PHPickerViewController?
        private var didAppear = false

        override func viewDidAppear(_ animated: Bool) {
            super.viewDidAppear(animated)
            guard !didAppear else { return }
            didAppear = true
            appeared.fulfill()
        }

        override func present(_ controller: UIViewController, animated: Bool, completion: (() -> Void)? = nil) {
            super.present(controller, animated: animated) {
                completion?()
                if let panel = controller as? PHPickerViewController {
                    self.picker = panel
                    self.pickerPresented.fulfill()
                }
            }
        }
    }

    private func rendererFormat() -> UIGraphicsImageRendererFormat {
        let format = UIGraphicsImageRendererFormat()
        format.scale = 1
        return format
    }

    private final class Selection: NSObject, PhotoSelectionCallback {
        let complete: () -> Void
        var state = ""
        init(_ complete: @escaping () -> Void) { self.complete = complete }
        func selected(bytes: KotlinByteArray, contentType: String) { state = "selected"; complete() }
        func cancelled() { state = "cancelled"; complete() }
        func unavailable() { state = "unavailable"; complete() }
    }
}
