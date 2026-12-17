package android.graphics;

import java.util.ArrayList;
import java.util.List;

public class Canvas {
    public Canvas() {}
    public Canvas(Bitmap bitmap) {}
    public void scale(float sx, float sy) {}
    public void drawBitmap(Bitmap bitmap, Rect src, RectF dst, Paint paint) {}
    public final List<RectF> clips = new ArrayList<>();
    public final List<RectF> saveLayers = new ArrayList<>();
    public final List<RectF> drawnRects = new ArrayList<>();
    public final List<RectF> drawnPaths = new ArrayList<>();
    public final List<Boolean> drawnShadows = new ArrayList<>();
    public final List<Float> drawnClipBottoms = new ArrayList<>();
    public int saveCount;
    public float tx, ty;
    private final List<RectF> savedClips = new ArrayList<>();
    private RectF currentClip;

    private void rememberClip() {
        drawnClipBottoms.add(currentClip == null ? Float.POSITIVE_INFINITY : currentClip.bottom);
    }

    public int save() {
        int token = saveCount++;
        if (savedClips.size() <= token) {
            savedClips.add(currentClip);
        } else {
            savedClips.set(token, currentClip);
        }
        return token;
    }

    public int saveLayer(RectF bounds, Paint paint) {
        saveLayers.add(bounds == null ? null : new RectF(bounds.left, bounds.top, bounds.right, bounds.bottom));
        return save();
    }

    public int saveLayer(float left, float top, float right, float bottom, Paint paint) {
        saveLayers.add(new RectF(left, top, right, bottom));
        return save();
    }

    public void restore() {
        restoreToCount(saveCount - 1);
        if (saveCount == 0) {
            tx = 0;
            ty = 0;
        }
    }

    public void restoreToCount(int count) {
        saveCount = count;
        currentClip = count >= 0 && count < savedClips.size() ? savedClips.get(count) : null;
    }

    public void translate(float dx, float dy) {
        tx += dx;
        ty += dy;
    }

    public boolean clipRect(float left, float top, float right, float bottom) {
        RectF rect = new RectF(left + tx, top + ty, right + tx, bottom + ty);
        clips.add(rect);
        if (currentClip == null) {
            currentClip = new RectF(rect.left, rect.top, rect.right, rect.bottom);
        } else {
            currentClip = new RectF(Math.max(currentClip.left, rect.left), Math.max(currentClip.top, rect.top),
                    Math.min(currentClip.right, rect.right), Math.min(currentClip.bottom, rect.bottom));
        }
        return true;
    }

    public void drawRect(float left, float top, float right, float bottom, Paint paint) {
        drawnRects.add(new RectF(left + tx, top + ty, right + tx, bottom + ty));
        drawnShadows.add(paint != null && paint.hasShadow);
        rememberClip();
    }

    public void drawRect(RectF rect, Paint paint) {
        drawRect(rect.left, rect.top, rect.right, rect.bottom, paint);
    }

    public void drawRoundRect(RectF rect, float rx, float ry, Paint paint) {
        drawRect(rect, paint);
    }

    public void drawLine(float startX, float startY, float stopX, float stopY, Paint paint) {
        float half = paint != null ? paint.strokeWidth / 2 : 0;
        drawnRects.add(new RectF(Math.min(startX, stopX) + tx, Math.min(startY, stopY) - half + ty,
                Math.max(startX, stopX) + tx, Math.max(startY, stopY) + half + ty));
        drawnShadows.add(paint != null && paint.hasShadow);
        rememberClip();
    }

    public void drawPath(Path path, Paint paint) {
        if (path.maxX >= path.minX) {
            drawnPaths.add(new RectF(path.minX + tx, path.minY + ty, path.maxX + tx, path.maxY + ty));
            drawnShadows.add(paint != null && paint.hasShadow);
            rememberClip();
        }
    }

    public void drawColor(int color, PorterDuff.Mode mode) {}
}
