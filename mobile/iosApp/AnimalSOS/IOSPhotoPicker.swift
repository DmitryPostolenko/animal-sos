import AVFoundation
import ComposeApp
import ImageIO
import PhotosUI
import UIKit
import UniformTypeIdentifiers

enum IOSPhotoEncoding {
    static let maxBytes = 10 * 1024 * 1024
    private static let maxPixels = 40_000_000
    private static let maxEdge = 2048

    static func jpeg(file: URL) -> Data? {
        // The provider owns this temporary file for the duration of its completion handler.
        guard let values = try? file.resourceValues(forKeys: [.isRegularFileKey, .fileSizeKey]),
              values.isRegularFile == true, let size = values.fileSize, (1...maxBytes).contains(size),
              let source = CGImageSourceCreateWithURL(file as CFURL, [kCGImageSourceShouldCache: false] as CFDictionary)
        else { return nil }
        return jpeg(source: source)
    }

    static func jpeg(source: CGImageSource) -> Data? {
        guard let type = CGImageSourceGetType(source) as String?,
              [UTType.jpeg, .png, .heic, .heif].contains(where: { $0.identifier == type }),
              CGImageSourceGetCount(source) == 1,
              let properties = CGImageSourceCopyPropertiesAtIndex(source, 0, nil) as? [CFString: Any],
              let width = properties[kCGImagePropertyPixelWidth] as? Int,
              let height = properties[kCGImagePropertyPixelHeight] as? Int,
              width > 0, height > 0, width <= maxPixels / height
        else { return nil }
        let options: [CFString: Any] = [
            kCGImageSourceCreateThumbnailFromImageAlways: true,
            kCGImageSourceCreateThumbnailWithTransform: true,
            kCGImageSourceThumbnailMaxPixelSize: maxEdge,
            kCGImageSourceShouldCacheImmediately: true
        ]
        guard let pixels = CGImageSourceCreateThumbnailAtIndex(source, 0, options as CFDictionary) else { return nil }
        return jpeg(image: UIImage(cgImage: pixels))
    }

    static func jpeg(image: UIImage) -> Data? {
        guard let pixels = image.cgImage, pixels.height > 0, pixels.width > 0,
              pixels.width <= maxPixels / pixels.height else { return nil }
        let size = image.size
        guard size.width > 0, size.height > 0 else { return nil }
        let scale = min(image.scale, CGFloat(maxEdge) / max(size.width, size.height))
        let target = CGSize(width: max(1, (size.width * scale).rounded()), height: max(1, (size.height * scale).rounded()))
        let format = UIGraphicsImageRendererFormat()
        format.opaque = true
        format.scale = 1
        format.preferredRange = .standard
        // Drawing UIImage applies camera orientation and copies pixels without its metadata.
        let encoded = UIGraphicsImageRenderer(size: target, format: format).jpegData(withCompressionQuality: 0.85) { ctx in
            let rect = CGRect(origin: .zero, size: target)
            ctx.cgContext.setFillColor(UIColor.white.cgColor)
            ctx.cgContext.fill(rect)
            image.draw(in: rect)
        }
        return (1...maxBytes).contains(encoded.count) ? encoded : nil
    }
}

final class IOSPhotoPicker: NSObject, PhotoPicker, PHPickerViewControllerDelegate,
                            UIImagePickerControllerDelegate, UINavigationControllerDelegate {
    weak var presenter: UIViewController?
    private var callback: PhotoSelectionCallback?
    private var request = UUID()
    private weak var activePicker: UIViewController?

    func pick(source: PhotoSource, callback: PhotoSelectionCallback) {
        guard self.callback == nil, let presenter, presenter.viewIfLoaded?.window != nil,
              presenter.presentedViewController == nil else { callback.unavailable(); return }
        self.callback = callback
        request = UUID()
        if source == .library {
            var configuration = PHPickerConfiguration()
            configuration.filter = .images
            configuration.selectionLimit = 1
            configuration.preferredAssetRepresentationMode = .current
            let picker = PHPickerViewController(configuration: configuration)
            picker.delegate = self
            present(picker)
        } else {
            guard UIImagePickerController.isSourceTypeAvailable(.camera) else { finish(nil); return }
            let id = request
            switch AVCaptureDevice.authorizationStatus(for: .video) {
            case .authorized: showCamera()
            case .notDetermined:
                AVCaptureDevice.requestAccess(for: .video) { allowed in
                    DispatchQueue.main.async {
                        guard id == self.request, self.callback != nil else { return }
                        if allowed { self.showCamera() } else { self.finish(nil) }
                    }
                }
            default: finish(nil)
            }
        }
    }

    private func showCamera() {
        let picker = UIImagePickerController()
        picker.sourceType = .camera
        picker.mediaTypes = [UTType.image.identifier]
        picker.cameraCaptureMode = .photo
        picker.delegate = self
        present(picker)
    }

    private func present(_ picker: UIViewController) {
        guard let presenter, presenter.viewIfLoaded?.window != nil, presenter.presentedViewController == nil
        else { finish(nil); return }
        activePicker = picker
        picker.modalPresentationStyle = .fullScreen
        presenter.present(picker, animated: true)
    }

    func picker(_ picker: PHPickerViewController, didFinishPicking results: [PHPickerResult]) {
        guard activePicker === picker else { return }
        let id = request
        picker.dismiss(animated: true) {
            guard id == self.request else { return }
            guard let provider = results.first?.itemProvider else { self.cancel(); return }
            provider.loadFileRepresentation(forTypeIdentifier: UTType.image.identifier) { url, _ in
                let jpeg = autoreleasepool { url.flatMap(IOSPhotoEncoding.jpeg(file:)) }
                DispatchQueue.main.async { if id == self.request { self.finish(jpeg) } }
            }
        }
    }

    func imagePickerController(_ picker: UIImagePickerController, didFinishPickingMediaWithInfo info: [UIImagePickerController.InfoKey: Any]) {
        guard activePicker === picker else { return }
        let id = request
        let image = info[.originalImage] as? UIImage
        picker.dismiss(animated: true) {
            DispatchQueue.global(qos: .userInitiated).async {
                let jpeg = autoreleasepool { image.flatMap(IOSPhotoEncoding.jpeg(image:)) }
                DispatchQueue.main.async { if id == self.request { self.finish(jpeg) } }
            }
        }
    }

    func imagePickerControllerDidCancel(_ picker: UIImagePickerController) {
        guard activePicker === picker else { return }
        let id = request
        picker.dismiss(animated: true) { if id == self.request { self.cancel() } }
    }

    func disconnect() {
        presenter = nil
        cancel()
    }

    private func cancel() {
        let completion = callback
        request = UUID()
        callback = nil
        activePicker = nil
        completion?.cancelled()
    }

    private func finish(_ jpeg: Data?) {
        guard let completion = callback else { return }
        request = UUID()
        callback = nil
        activePicker = nil
        guard presenter?.viewIfLoaded?.window?.windowScene?.activationState == .foregroundActive
        else { completion.unavailable(); return }
        guard let jpeg else { completion.unavailable(); return }
        IosPhotoBytesKt.deliverIosPhoto(callback: completion, jpeg: jpeg)
    }
}
