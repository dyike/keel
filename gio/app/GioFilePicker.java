// SPDX-License-Identifier: Unlicense OR MIT

package org.gioui;

import android.app.Activity;
import android.content.ClipData;
import android.content.ContentResolver;
import android.content.Context;
import android.content.Intent;
import android.database.Cursor;
import android.graphics.Bitmap;
import android.graphics.BitmapFactory;
import android.graphics.Matrix;
import android.media.ExifInterface;
import android.net.Uri;
import android.os.Build;
import android.provider.MediaStore;
import android.provider.OpenableColumns;

import java.io.File;
import java.io.FileOutputStream;
import java.io.InputStream;
import java.lang.ref.WeakReference;
import java.lang.reflect.Method;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;

/**
 * Native Android Photo Picker (API 33+) and Storage Access Framework document
 * picker helper for Keel's window.ChooseFiles. Selected content:// URIs are
 * streamed to temporary cache files on a background thread and delivered back
 * to Go as filesystem paths without holding entire files in JVM memory.
 */
final class GioFilePicker {
	static final int MODE_FILES = 0;
	static final int MODE_IMAGES = 1;
	static final int MODE_VIDEOS = 2;
	static final int MODE_IMAGES_AND_VIDEOS = 3;

	private static final int REQ_PICK = 0x4B45;
	private static final long RECOMPRESS_THRESHOLD = 4L * 1024L * 1024L;
	private static final int MAX_IMAGE_DIMENSION = 2048;
	private static final long STALE_TEMP_AGE_MS = 24L * 60L * 60L * 1000L;
	private static final String TEMP_PREFIX = "keel-photo-";

	private static final Object LOCK = new Object();
	private static WeakReference<Activity> activeActivity = new WeakReference<Activity>(null);
	private static long pendingCallbackId;
	private static int pendingMode;

	private GioFilePicker() {}

	private static native void nativeOnFilePicked(long callbackId, String path);
	private static native void nativeOnPickDone(long callbackId, String errMsg);

	static void setActivity(Activity activity) {
		synchronized (LOCK) {
			activeActivity = new WeakReference<Activity>(activity);
		}
	}

	static void clearActivity(Activity activity) {
		synchronized (LOCK) {
			if (activeActivity.get() == activity) {
				activeActivity = new WeakReference<Activity>(null);
			}
		}
	}

	private static Activity getActivity() {
		synchronized (LOCK) {
			return activeActivity.get();
		}
	}

	static void pick(final long callbackId, final int mode, final boolean multiple, final String mimeTypes) {
		final Activity activity = getActivity();
		if (activity == null || activity.isFinishing() || (Build.VERSION.SDK_INT >= 17 && activity.isDestroyed())) {
			nativeOnPickDone(callbackId, "activity_unavailable");
			return;
		}
		Intent intent = buildIntent(activity, mode, multiple, parseMimeTypes(mimeTypes));
		synchronized (LOCK) {
			if (pendingCallbackId != 0) {
				nativeOnPickDone(callbackId, "picker_busy");
				return;
			}
			pendingCallbackId = callbackId;
			pendingMode = mode;
		}
		try {
			activity.startActivityForResult(intent, REQ_PICK);
		} catch (Throwable t) {
			synchronized (LOCK) {
				if (pendingCallbackId == callbackId) {
					pendingCallbackId = 0;
				}
			}
			String msg = t.getMessage();
			nativeOnPickDone(callbackId, msg != null && !msg.isEmpty() ? msg : "picker_open_failed");
		}
	}

	static boolean onActivityResult(int requestCode, int resultCode, Intent data) {
		if (requestCode != REQ_PICK) {
			return false;
		}
		final long callbackId;
		final int mode;
		synchronized (LOCK) {
			callbackId = pendingCallbackId;
			mode = pendingMode;
			pendingCallbackId = 0;
		}
		if (callbackId == 0) {
			return true;
		}
		if (resultCode != Activity.RESULT_OK || data == null) {
			nativeOnPickDone(callbackId, "");
			return true;
		}
		final List<Uri> uris = new ArrayList<Uri>();
		ClipData clip = data.getClipData();
		if (clip != null && clip.getItemCount() > 0) {
			for (int i = 0; i < clip.getItemCount(); i++) {
				Uri u = clip.getItemAt(i).getUri();
				if (u != null) {
					uris.add(u);
				}
			}
		} else if (data.getData() != null) {
			uris.add(data.getData());
		}
		if (uris.isEmpty()) {
			nativeOnPickDone(callbackId, "");
			return true;
		}
		Activity activity = getActivity();
		final Context appCtx = activity != null ? activity.getApplicationContext() : null;
		if (appCtx == null) {
			nativeOnPickDone(callbackId, "context_unavailable");
			return true;
		}
		new Thread(new Runnable() {
			@Override
			public void run() {
				materializeSelection(appCtx, callbackId, mode, uris);
			}
		}, "keel-file-picker").start();
		return true;
	}

	private static Intent buildIntent(Activity activity, int mode, boolean multiple, String[] mimeTypes) {
		if (mode == MODE_IMAGES || mode == MODE_VIDEOS || mode == MODE_IMAGES_AND_VIDEOS) {
			if (Build.VERSION.SDK_INT >= 33) {
				Intent modern = new Intent("android.provider.action.PICK_IMAGES");
				if (mode == MODE_IMAGES) {
					modern.setType("image/*");
				} else if (mode == MODE_VIDEOS) {
					modern.setType("video/*");
				}
				// Omitting setType on MODE_IMAGES_AND_VIDEOS lets Android's
				// native Photo Picker display both photos and videos.
				if (multiple) {
					int limit = queryPickImagesMaxLimit();
					if (limit > 1) {
						modern.putExtra("android.provider.extra.PICK_IMAGES_MAX", limit);
					}
				}
				if (modern.resolveActivity(activity.getPackageManager()) != null) {
					return modern;
				}
			}
			Intent fallback = new Intent(Intent.ACTION_GET_CONTENT);
			fallback.addCategory(Intent.CATEGORY_OPENABLE);
			if (mode == MODE_IMAGES) {
				fallback.setType("image/*");
			} else if (mode == MODE_VIDEOS) {
				fallback.setType("video/*");
			} else {
				fallback.setType("*/*");
				fallback.putExtra(Intent.EXTRA_MIME_TYPES, new String[]{"image/*", "video/*"});
			}
			if (multiple) {
				fallback.putExtra(Intent.EXTRA_ALLOW_MULTIPLE, true);
			}
			return fallback;
		}

		Intent doc = new Intent(Intent.ACTION_OPEN_DOCUMENT);
		doc.addCategory(Intent.CATEGORY_OPENABLE);
		if (mimeTypes.length == 1) {
			doc.setType(mimeTypes[0]);
		} else {
			doc.setType("*/*");
			if (mimeTypes.length > 1) {
				doc.putExtra(Intent.EXTRA_MIME_TYPES, mimeTypes);
			}
		}
		if (multiple) {
			doc.putExtra(Intent.EXTRA_ALLOW_MULTIPLE, true);
		}
		if (doc.resolveActivity(activity.getPackageManager()) == null) {
			doc.setAction(Intent.ACTION_GET_CONTENT);
		}
		return doc;
	}

	private static int queryPickImagesMaxLimit() {
		try {
			Method m = MediaStore.class.getMethod("getPickImagesMaxLimit");
			Object v = m.invoke(null);
			if (v instanceof Integer) {
				return ((Integer) v).intValue();
			}
		} catch (Throwable ignored) {
		}
		return 100;
	}

	private static String[] parseMimeTypes(String raw) {
		if (raw == null || raw.isEmpty()) {
			return new String[0];
		}
		String[] parts = raw.split("\n");
		List<String> out = new ArrayList<String>(parts.length);
		for (int i = 0; i < parts.length; i++) {
			String s = parts[i].trim();
			if (!s.isEmpty()) {
				out.add(s);
			}
		}
		return out.toArray(new String[out.size()]);
	}

	private static void materializeSelection(Context appCtx, long callbackId, int mode, List<Uri> uris) {
		File cacheDir = appCtx.getCacheDir();
		pruneStaleTempFiles(cacheDir);
		ContentResolver cr = appCtx.getContentResolver();
		int sent = 0;
		String lastErr = "";
		for (int i = 0; i < uris.size(); i++) {
			Uri uri = uris.get(i);
			try {
				String mime = cr.getType(uri);
				if (mime == null) {
					mime = "";
				}
				Meta meta = queryMeta(cr, uri);
				String ext = resolveExtension(meta.displayName, mime, mode);
				File outFile = null;
				if (shouldTranscodeImage(mime, ext, meta.size, mode)) {
					outFile = transcodeToJpegFile(cr, uri, cacheDir);
				}
				if (outFile == null) {
					outFile = copyUriToTempFile(cr, uri, cacheDir, ext);
				}
				if (outFile != null && outFile.length() > 0) {
					nativeOnFilePicked(callbackId, outFile.getAbsolutePath());
					sent++;
				} else if (outFile != null) {
					outFile.delete();
				}
			} catch (Throwable t) {
				if (lastErr.isEmpty()) {
					String msg = t.getMessage();
					lastErr = (msg != null && !msg.isEmpty()) ? msg : "read_selected_file_failed";
				}
			}
		}
		nativeOnPickDone(callbackId, sent > 0 ? "" : lastErr);
	}

	private static void pruneStaleTempFiles(File cacheDir) {
		if (cacheDir == null || !cacheDir.isDirectory()) {
			return;
		}
		File[] files = cacheDir.listFiles();
		if (files == null) {
			return;
		}
		long cutoff = System.currentTimeMillis() - STALE_TEMP_AGE_MS;
		for (int i = 0; i < files.length; i++) {
			File f = files[i];
			if (f.isFile() && f.getName().startsWith(TEMP_PREFIX) && f.lastModified() < cutoff) {
				f.delete();
			}
		}
	}

	private static final class Meta {
		String displayName = "";
		long size = -1;
	}

	private static Meta queryMeta(ContentResolver cr, Uri uri) {
		Meta meta = new Meta();
		Cursor cursor = null;
		try {
			cursor = cr.query(uri, new String[]{OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE}, null, null, null);
			if (cursor != null && cursor.moveToFirst()) {
				int nameIdx = cursor.getColumnIndex(OpenableColumns.DISPLAY_NAME);
				if (nameIdx >= 0) {
					String name = cursor.getString(nameIdx);
					if (name != null) {
						meta.displayName = name.trim();
					}
				}
				int sizeIdx = cursor.getColumnIndex(OpenableColumns.SIZE);
				if (sizeIdx >= 0 && !cursor.isNull(sizeIdx)) {
					meta.size = cursor.getLong(sizeIdx);
				}
			}
		} catch (Throwable ignored) {
		} finally {
			if (cursor != null) {
				cursor.close();
			}
		}
		return meta;
	}

	private static boolean shouldTranscodeImage(String mime, String ext, long size, int mode) {
		String lowerMime = mime.toLowerCase(Locale.US);
		String lowerExt = ext.toLowerCase(Locale.US);
		boolean isImage = lowerMime.startsWith("image/")
				|| lowerExt.equals(".jpg") || lowerExt.equals(".jpeg")
				|| lowerExt.equals(".png") || lowerExt.equals(".webp")
				|| lowerExt.equals(".gif") || lowerExt.equals(".heic")
				|| lowerExt.equals(".heif") || lowerExt.equals(".bmp");
		if (!isImage) {
			return false;
		}
		// Never transcode GIFs (preserve animation).
		if (lowerMime.equals("image/gif") || lowerExt.equals(".gif")) {
			return false;
		}
		boolean standard = lowerMime.equals("image/png") || lowerMime.equals("image/jpeg")
				|| lowerMime.equals("image/webp")
				|| (lowerMime.isEmpty() && (lowerExt.equals(".png") || lowerExt.equals(".jpg") || lowerExt.equals(".jpeg") || lowerExt.equals(".webp")));
		if (!standard) {
			return true;
		}
		return mode != MODE_FILES && size > RECOMPRESS_THRESHOLD;
	}

	private static String resolveExtension(String displayName, String mime, int mode) {
		if (displayName != null) {
			int dot = displayName.lastIndexOf('.');
			if (dot > 0 && dot < displayName.length() - 1) {
				String ext = sanitizeExtension(displayName.substring(dot));
				if (!ext.isEmpty()) {
					return ext;
				}
			}
		}
		String m = mime != null ? mime.toLowerCase(Locale.US) : "";
		if (m.equals("image/png")) return ".png";
		if (m.equals("image/jpeg") || m.equals("image/jpg")) return ".jpg";
		if (m.equals("image/webp")) return ".webp";
		if (m.equals("image/gif")) return ".gif";
		if (m.equals("image/heic")) return ".heic";
		if (m.equals("image/heif")) return ".heif";
		if (m.equals("video/mp4")) return ".mp4";
		if (m.equals("video/quicktime")) return ".mov";
		if (m.equals("video/x-m4v")) return ".m4v";
		if (m.equals("video/webm")) return ".webm";
		if (m.equals("video/x-matroska")) return ".mkv";
		if (m.equals("video/3gpp")) return ".3gp";
		if (m.equals("video/x-msvideo")) return ".avi";
		if (m.equals("video/ogg")) return ".ogv";
		if (m.equals("application/pdf")) return ".pdf";
		if (m.equals("text/plain")) return ".txt";
		if (m.startsWith("video/")) return ".mp4";
		if (m.startsWith("image/")) return ".jpg";
		if (mode == MODE_VIDEOS) return ".mp4";
		if (mode == MODE_IMAGES) return ".jpg";
		return ".bin";
	}

	private static String sanitizeExtension(String ext) {
		if (ext == null || ext.length() < 2 || ext.length() > 12 || ext.charAt(0) != '.') {
			return "";
		}
		StringBuilder sb = new StringBuilder(ext.length());
		sb.append('.');
		for (int i = 1; i < ext.length(); i++) {
			char c = ext.charAt(i);
			if ((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')) {
				sb.append(Character.toLowerCase(c));
			} else {
				return "";
			}
		}
		return sb.toString();
	}

	private static File copyUriToTempFile(ContentResolver cr, Uri uri, File cacheDir, String ext) throws Exception {
		InputStream in = cr.openInputStream(uri);
		if (in == null) {
			return null;
		}
		File outFile = File.createTempFile(TEMP_PREFIX, ext, cacheDir);
		boolean ok = false;
		try {
			FileOutputStream out = new FileOutputStream(outFile);
			try {
				byte[] buf = new byte[64 * 1024];
				int n;
				while ((n = in.read(buf)) > 0) {
					out.write(buf, 0, n);
				}
				out.flush();
				ok = true;
			} finally {
				out.close();
			}
			return outFile;
		} finally {
			in.close();
			if (!ok) {
				outFile.delete();
			}
		}
	}

	private static File transcodeToJpegFile(ContentResolver cr, Uri uri, File cacheDir) {
		try {
			BitmapFactory.Options bounds = new BitmapFactory.Options();
			bounds.inJustDecodeBounds = true;
			InputStream s1 = cr.openInputStream(uri);
			if (s1 == null) {
				return null;
			}
			try {
				BitmapFactory.decodeStream(s1, null, bounds);
			} finally {
				s1.close();
			}
			if (bounds.outWidth <= 0 || bounds.outHeight <= 0) {
				return null;
			}
			int sample = 1;
			while ((bounds.outWidth / sample) > MAX_IMAGE_DIMENSION * 2 || (bounds.outHeight / sample) > MAX_IMAGE_DIMENSION * 2) {
				sample *= 2;
			}
			BitmapFactory.Options opts = new BitmapFactory.Options();
			opts.inSampleSize = sample;
			InputStream s2 = cr.openInputStream(uri);
			if (s2 == null) {
				return null;
			}
			Bitmap bmp;
			try {
				bmp = BitmapFactory.decodeStream(s2, null, opts);
			} finally {
				s2.close();
			}
			if (bmp == null) {
				return null;
			}
			try {
				int rotation = readExifRotation(cr, uri);
				int w = bmp.getWidth();
				int h = bmp.getHeight();
				int maxSide = Math.max(w, h);
				Bitmap scaled = bmp;
				if (maxSide > MAX_IMAGE_DIMENSION || rotation != 0) {
					Matrix m = new Matrix();
					if (maxSide > MAX_IMAGE_DIMENSION) {
						float scale = (float) MAX_IMAGE_DIMENSION / (float) maxSide;
						m.postScale(scale, scale);
					}
					if (rotation != 0) {
						m.postRotate(rotation);
					}
					scaled = Bitmap.createBitmap(bmp, 0, 0, w, h, m, true);
				}
				File outFile = File.createTempFile(TEMP_PREFIX, ".jpg", cacheDir);
				boolean ok = false;
				try {
					FileOutputStream out = new FileOutputStream(outFile);
					try {
						ok = scaled.compress(Bitmap.CompressFormat.JPEG, 88, out);
						out.flush();
					} finally {
						out.close();
					}
					return ok ? outFile : null;
				} finally {
					if (!ok) {
						outFile.delete();
					}
					if (scaled != bmp) {
						scaled.recycle();
					}
				}
			} finally {
				bmp.recycle();
			}
		} catch (Throwable ignored) {
			return null;
		}
	}

	private static int readExifRotation(ContentResolver cr, Uri uri) {
		if (Build.VERSION.SDK_INT < 24) {
			return 0;
		}
		InputStream in = null;
		try {
			in = cr.openInputStream(uri);
			if (in == null) {
				return 0;
			}
			ExifInterface exif = new ExifInterface(in);
			int ori = exif.getAttributeInt(ExifInterface.TAG_ORIENTATION, ExifInterface.ORIENTATION_NORMAL);
			if (ori == ExifInterface.ORIENTATION_ROTATE_90) return 90;
			if (ori == ExifInterface.ORIENTATION_ROTATE_180) return 180;
			if (ori == ExifInterface.ORIENTATION_ROTATE_270) return 270;
		} catch (Throwable ignored) {
		} finally {
			if (in != null) {
				try { in.close(); } catch (Throwable ignored) {}
			}
		}
		return 0;
	}
}
