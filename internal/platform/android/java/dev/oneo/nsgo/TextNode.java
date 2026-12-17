package dev.oneo.nsgo;

import android.content.Context;
import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.Color;
import android.graphics.DashPathEffect;
import android.graphics.Paint;
import android.graphics.Path;
import android.graphics.PorterDuff;
import android.graphics.PorterDuffXfermode;
import android.graphics.Rect;
import android.graphics.RectF;
import android.graphics.Typeface;
import android.text.Layout;
import android.text.Spanned;
import android.text.StaticLayout;
import android.text.TextPaint;
import android.text.style.MetricAffectingSpan;
import android.view.MotionEvent;
import android.view.View;
import java.util.HashMap;
import java.util.Objects;

/**
 * A text node: it draws the StaticLayout the engine laid out, where the
 * engine placed it. A group: the views of its attachments are its
 * children, drawn over the text where the engine placed them, and take
 * their own touches.
 */
class TextNode extends BoundedLayout {
    private static final PorterDuffXfermode TINT_MODE = new PorterDuffXfermode(PorterDuff.Mode.SRC_IN);

    private StaticLayout layout;
    /** Per-line draw layouts with hidden spans skipped, or null when the text has none. */
    private Text.DrawnLine[] drawnLines;
    private int x, y;
    /** The lines a clipped text shows, 0 for all. */
    private int clipLines;
    /** The text shadow behind glyphs and drawn decorations, or null for none. */
    private Text.Shadow shadow;
    /** Whether the current layout's ink reaches past this view's bounds. */
    private boolean overflows;
    /** Where the last touch went down, NaN once a press has used it. */
    private float downX = Float.NaN, downY;
    private final Paint backgroundPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final RectF backgroundRect = new RectF();
    private final Paint linePaint = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Path wave = new Path();
    private final RectF ink = new RectF();
    private final Paint tintPaint = new Paint();
    /** Whether the text selects, as driver.Selectable, and its highlight's color, 0 for the theme's. */
    int selectable;
    TextCopy copy = TextCopy.EMPTY;
    private int selectionColor;
    /** The UTF-16 range a selection highlights, and its outline. */
    private int selStart, selEnd;
    private final Path selection = new Path();
    private final Paint selectionPaint = new Paint(Paint.ANTI_ALIAS_FLAG);
    /** Stepped raster scale (>1 when inside a scaled view or zooming scroll). */
    private float rasterScale = 1f;
    private Bitmap backing;
    private boolean backingDirty = true;
    private final RectF backingDst = new RectF();
    private final Paint backingPaint = new Paint(Paint.ANTI_ALIAS_FLAG | Paint.FILTER_BITMAP_FLAG);

    TextNode(Context context) {
        super(context);
        setWillNotDraw(false);
        // Inline attachments may overflow until the first layout establishes every child's bounds.
        setClipChildren(false);
        setClipToPadding(false);
    }

    float rasterScale() {
        return rasterScale;
    }

    void setRasterScale(float scale) {
        float next = scale > 1f ? scale : 1f;
        if (next == rasterScale) return;
        rasterScale = next;
        backingDirty = true;
        if (rasterScale <= 1f) releaseBacking();
        invalidate();
    }

    private void releaseBacking() {
        if (backing != null) {
            backing.recycle();
            backing = null;
        }
        backingDirty = true;
    }

    @Override
    protected void onDetachedFromWindow() {
        super.onDetachedFromWindow();
        releaseBacking();
    }

    /**
     * Draws layout at (x, y) from now on, only its first clipLines lines
     * when that is more than 0, and drops the layout it replaces.
     */
    void setLayout(StaticLayout layout, int x, int y, int clipLines) {
        setLayout(layout, x, y, clipLines, null);
    }

    /**
     * Draws layout at (x, y) with shadow (or null for none), only its first
     * clipLines lines when that is more than 0, and drops the layout it replaces.
     */
    void setLayout(StaticLayout layout, int x, int y, int clipLines, Text.Shadow shadow) {
        boolean hadOverflow = overflows;
        this.layout = layout;
        this.drawnLines = Text.drawLines(layout, clipLines);
        this.x = x;
        this.y = y;
        this.clipLines = clipLines;
        this.shadow = shadow != null && (shadow.color >>> 24) != 0 ? shadow : null;
        overflows = overflowsBox();
        if (overflows != hadOverflow) reportInk();
        this.backingDirty = true;
        if (layout == null) releaseBacking();
        invalidate();
        if ((hadOverflow || overflows) && getParent() instanceof View) {
            ((View) getParent()).invalidate();
        }
    }

    @Override
    protected void onSizeChanged(int w, int h, int oldw, int oldh) {
        super.onSizeChanged(w, h, oldw, oldh);
        overflows = overflowsBox();
        reportInk();
        backingDirty = true;
    }

    @Override boolean containsInk() {
        return !overflows && super.containsInk();
    }

    StaticLayout layout() {
        return layout;
    }

    /** Where the layout is drawn in the view, in pixels. */
    int textX() {
        return x;
    }

    int textY() {
        return y;
    }

    void selectable(int selectable, int color) {
        this.selectable = selectable;
        selectionColor = color;
    }

    /** Highlights the UTF-16 range from start to end; none when they are equal. */
    void select(int start, int end) {
        if (start == selStart && end == selEnd) return;
        selStart = start;
        selEnd = end;
        backingDirty = true;
        invalidate();
    }

    @Override
    public boolean onTouchEvent(MotionEvent e) {
        int action = e.getActionMasked();
        if (action == MotionEvent.ACTION_DOWN) {
            downX = e.getX();
            downY = e.getY();
        } else if (action == MotionEvent.ACTION_CANCEL) {
            downX = Float.NaN;
        }
        return super.onTouchEvent(e);
    }

    /**
     * The UTF-8 byte offset of the character the press went down on, or -1
     * when it missed the text or came without a touch, as from TalkBack.
     */
    int pressedIndex() {
        float px = downX - x, py = downY - y;
        downX = Float.NaN;
        return indexAt(layout, clipLines, px, py);
    }

    /**
     * The UTF-8 byte offset of the character at (px, py) in layout, or -1
     * when the point misses the visible lines or no touch was recorded.
     */
    static int indexAt(Layout layout, int clipLines, float px, float py) {
        if (layout == null || Float.isNaN(px) || Float.isNaN(py) || py < 0 || py >= layout.getHeight()) return -1;
        int lines = layout.getLineCount();
        if (lines <= 0) return -1;
        int line = layout.getLineForVertical((int) py);
        if (line < 0 || line >= lines) return -1;
        if (clipLines > 0 && line >= clipLines) return -1;
        if (px < layout.getLineLeft(line) || px >= layout.getLineRight(line)) return -1;
        int lineStart = layout.getLineStart(line);
        int lineEnd = breakStart(layout, line);
        if (lineEnd <= lineStart) return -1;
        CharSequence text = layout.getText();
        // The offset is the nearest caret position; step back to the
        // character under the point.
        int offset = layout.getOffsetForHorizontal(line, px);
        if (offset >= lineEnd) {
            offset = lineEnd - 1;
        } else if (offset > lineStart) {
            int prev = offset - 1;
            if (prev > lineStart && Character.isLowSurrogate(text.charAt(prev))) prev--;
            boolean rtl = layout.isRtlCharAt(prev);
            float caret = layout.getPrimaryHorizontal(offset);
            if (rtl ? caret < px : caret > px) offset = prev;
        }
        if (offset < lineStart || offset >= lineEnd) return -1;
        if (offset > lineStart && Character.isLowSurrogate(text.charAt(offset))) offset--;
        return utf8Length(text, offset);
    }

    /**
     * Where a line's break begins: its end, or before the character that
     * ends it ("\r\n" as one). Carets and character hit tests stay before it.
     */
    static int breakStart(Layout l, int line) {
        int start = l.getLineStart(line), end = l.getLineEnd(line);
        if (end <= start) return end;
        CharSequence text = l.getText();
        char c = text.charAt(end - 1);
        if (c != '\n' && c != '\r' && c != '\u0085' && c != '\u2028' && c != '\u2029') return end;
        return c == '\n' && end - 1 > start && text.charAt(end - 2) == '\r' ? end - 2 : end - 1;
    }

    /** The UTF-8 length of the first end chars of s. */
    static int utf8Length(CharSequence s, int end) {
        int n = 0;
        for (int i = 0; i < end; i++) {
            char c = s.charAt(i);
            if (c < 0x80) {
                n += 1;
            } else if (c < 0x800) {
                n += 2;
            } else if (Character.isHighSurrogate(c) && i + 1 < end && Character.isLowSurrogate(s.charAt(i + 1))) {
                n += 4;
                i++;
            } else {
                n += 3;
            }
        }
        return n;
    }

    @Override
    protected void onDraw(Canvas canvas) {
        if (layout == null) return;
        if (rasterScale > 1f) {
            // The backing holds the view's box and the ink reaching past it: decorations and shadows.
            inkBounds(ink);
            int ox = Math.min(0, (int) Math.floor(ink.left));
            int oy = Math.min(0, (int) Math.floor(ink.top));
            int right = Math.max(getWidth(), (int) Math.ceil(ink.right));
            int bottom = Math.max(getHeight(), (int) Math.ceil(ink.bottom));
            int cw = right - ox, ch = bottom - oy;
            float eff = RasterScale.boundedScale(cw, ch, rasterScale);
            if (eff > 1f) {
                int bw = RasterScale.scaledPixels(cw, eff);
                int bh = RasterScale.scaledPixels(ch, eff);
                if (backing == null || backing.getWidth() != bw || backing.getHeight() != bh) {
                    releaseBacking();
                    backing = Bitmap.createBitmap(bw, bh, Bitmap.Config.ARGB_8888);
                    backingDirty = true;
                }
                if (backingDirty) {
                    backing.eraseColor(Color.TRANSPARENT);
                    Canvas bmCanvas = new Canvas(backing);
                    bmCanvas.scale((float) bw / cw, (float) bh / ch);
                    bmCanvas.translate(-ox, -oy);
                    drawContent(bmCanvas, true);
                    backingDirty = false;
                }
                backingDst.set(ox, oy, right, bottom);
                canvas.drawBitmap(backing, null, backingDst, backingPaint);
                return;
            }
        }
        drawContent(canvas, false);
    }

    private void drawContent(Canvas canvas, boolean linearText) {
        TextPaint paint = layout.getPaint();
        int origFlags = paint.getFlags();
        if (linearText) {
            paint.setFlags(origFlags | Paint.LINEAR_TEXT_FLAG | Paint.SUBPIXEL_TEXT_FLAG);
        }
        try {
            // A bound color paints over the whole text, in a layer grown to hold decorations and shadows that reach past the view's box.
            int tinted = -1;
            if (tint != 0) {
                inkBounds(ink);
                tinted = canvas.saveLayer(ink.left, ink.top, ink.right, ink.bottom, null);
            }
            canvas.save();
            canvas.translate(x, y);
            boolean cut = clipLines > 0 && layout.getLineCount() > clipLines;
            float shownHeight = cut ? layout.getLineTop(clipLines) : layout.getHeight();
            if (cut) {
                canvas.save();
                clipShown(canvas, shownHeight);
            }
            drawBackgrounds(canvas);
            if (selEnd > selStart) {
                int color = selectionColor;
                if (color == 0) {
                    android.util.TypedValue v = new android.util.TypedValue();
                    color = !getContext().getTheme().resolveAttribute(android.R.attr.textColorHighlight, v, true) ? 0x6633b5e5
                            : v.resourceId != 0 ? getContext().getColor(v.resourceId) : v.data;
                }
                selectionPaint.setColor(color);
                layout.getSelectionPath(selStart, Math.min(selEnd, layout.getText().length()), selection);
                canvas.drawPath(selection, selectionPaint);
            }
            if (drawnLines != null) {
                for (Text.DrawnLine dl : drawnLines) {
                    canvas.save();
                    canvas.translate(dl.dx, dl.dy);
                    dl.layout.draw(canvas);
                    canvas.restore();
                }
            } else {
                layout.draw(canvas);
            }
            if (cut) canvas.restore();
            drawDecorations(canvas, cut, shownHeight);
            canvas.restore();
            if (tinted >= 0) {
                tintPaint.setColor(tint);
                tintPaint.setXfermode(TINT_MODE);
                canvas.drawRect(ink, tintPaint);
                canvas.restoreToCount(tinted);
            }
        } finally {
            if (linearText) paint.setFlags(origFlags);
        }
    }

    /** The ARGB color an animated value paints the whole text in; 0 for none. */
    private int tint;

    void setTint(int argb) {
        if (argb == tint) return;
        tint = argb;
        backingDirty = true;
        invalidate();
        if (overflows && getParent() instanceof View) {
            ((View) getParent()).invalidate();
        }
    }

    /** Reports whether the laid-out ink extends past this view's bounds. */
    private boolean overflowsBox() {
        if (layout == null) return false;
        if (shadow == null && !(layout.getText() instanceof Spanned)) {
            boolean clipped = clipLines > 0 && layout.getLineCount() > clipLines;
            float textH = clipped ? layout.getLineTop(clipLines) : layout.getHeight();
            return x < 0 || y < 0 || x + layout.getWidth() > getWidth() || y + textH > getHeight();
        }
        inkBounds(ink);
        return ink.left < 0 || ink.top < 0 || ink.right > getWidth() || ink.bottom > getHeight();
    }

    /**
     * Writes into out the view-local pixel bounds covering this view and any
     * text backgrounds, decoration lines and shadow reaching past its box.
     */
    void inkBounds(RectF out) {
        float left = 0, top = 0, right = getWidth(), bottom = getHeight();
        if (layout == null) {
            out.set(left, top, right, bottom);
            return;
        }
        boolean clipped = clipLines > 0 && layout.getLineCount() > clipLines;
        float textW = layout.getWidth();
        float textH = clipped ? layout.getLineTop(clipLines) : layout.getHeight();
        float drawnLeft = x, drawnTop = y, drawnRight = x + textW, drawnBottom = y + textH;
        float shadowLeft = drawnLeft, shadowTop = drawnTop, shadowRight = drawnRight, shadowBottom = drawnBottom;
        float decoBottom = y + textH;
        boolean decoBelow = false;
        CharSequence text = layout.getText();
        if (text instanceof Spanned) {
            Spanned spanned = (Spanned) text;
            int lines = layout.getLineCount();
            for (Text.Background bg : spanned.getSpans(0, text.length(), Text.Background.class)) {
                int start = spanned.getSpanStart(bg), end = spanned.getSpanEnd(bg);
                for (int line = layout.getLineForOffset(start); line < lines; line++) {
                    int lineStart = layout.getLineStart(line), lineEnd = layout.getLineVisibleEnd(line);
                    if (lineStart >= end) break;
                    int a = Math.max(start, lineStart), b = Math.min(end, lineEnd);
                    if (a >= b) continue;
                    float x1 = layout.getPrimaryHorizontal(a);
                    float x2 = b < layout.getLineEnd(line) ? layout.getPrimaryHorizontal(b) : layout.getLineRight(line);
                    if (layout.getParagraphDirection(line) < 0 && b >= lineEnd) x2 = layout.getLineLeft(line);
                    float baseline = layout.getLineBaseline(line);
                    drawnLeft = Math.min(drawnLeft, x + Math.min(x1, x2));
                    drawnTop = Math.min(drawnTop, y + baseline + bg.top);
                    drawnRight = Math.max(drawnRight, x + Math.max(x1, x2));
                    drawnBottom = Math.max(drawnBottom, y + baseline + bg.bottom);
                }
            }
            for (Text.Decoration d : spanned.getSpans(0, text.length(), Text.Decoration.class)) {
                int start = spanned.getSpanStart(d), end = spanned.getSpanEnd(d);
                float vpad = decorationVerticalPad(d);
                float hpad = d.style == Protocol.DECORATION_WAVY ? d.thickness / 2 + 1 : 1;
                for (int line = layout.getLineForOffset(start); line < lines; line++) {
                    int lineStart = layout.getLineStart(line), lineEnd = layout.getLineEnd(line);
                    if (lineStart >= end) break;
                    if (clipped && layout.getLineTop(line) >= textH) break;
                    boolean through = clipped && layout.getLineBottom(line) > textH + 1;
                    int a = Math.max(start, lineStart), b = Math.min(end, lineEnd);
                    if (layout.getEllipsisCount(line) > 0) b = Math.min(b, lineStart + layout.getEllipsisStart(line));
                    if (a >= b) continue;
                    if (through) continue;
                    float x1 = layout.getPrimaryHorizontal(a);
                    float x2 = b < lineEnd ? layout.getPrimaryHorizontal(b) : layout.getLineRight(line);
                    if (layout.getParagraphDirection(line) < 0 && b >= lineEnd) x2 = layout.getLineLeft(line);
                    float dx0 = x + Math.min(x1, x2) - hpad, dx1 = x + Math.max(x1, x2) + hpad;
                    float baseline = layout.getLineBaseline(line) - d.shift;
                    if (d.underline) {
                        float under = d.autoUnder ? underlineBelow(spanned, a, b, d) : d.under;
                        float dy = y + baseline + under;
                        decoBottom = Math.max(decoBottom, dy + vpad);
                        decoBelow |= dy + vpad > y + textH;
                        drawnLeft = Math.min(drawnLeft, dx0);
                        drawnTop = Math.min(drawnTop, dy - vpad);
                        drawnRight = Math.max(drawnRight, dx1);
                        drawnBottom = Math.max(drawnBottom, dy + vpad);
                        shadowLeft = Math.min(shadowLeft, dx0);
                        shadowTop = Math.min(shadowTop, dy - vpad);
                        shadowRight = Math.max(shadowRight, dx1);
                        shadowBottom = Math.max(shadowBottom, dy + vpad);
                    }
                    if (d.strike) {
                        float dy = y + baseline + d.through;
                        decoBottom = Math.max(decoBottom, dy + vpad);
                        decoBelow |= dy + vpad > y + textH;
                        drawnLeft = Math.min(drawnLeft, dx0);
                        drawnTop = Math.min(drawnTop, dy - vpad);
                        drawnRight = Math.max(drawnRight, dx1);
                        drawnBottom = Math.max(drawnBottom, dy + vpad);
                        shadowLeft = Math.min(shadowLeft, dx0);
                        shadowTop = Math.min(shadowTop, dy - vpad);
                        shadowRight = Math.max(shadowRight, dx1);
                        shadowBottom = Math.max(shadowBottom, dy + vpad);
                    }
                }
            }
        }
        if (shadow != null) {
            float blur = 2 * Math.max(shadow.radius, 0) + 1;
            drawnLeft = Math.min(drawnLeft, shadowLeft + shadow.dx - blur);
            drawnTop = Math.min(drawnTop, shadowTop + shadow.dy - blur);
            drawnRight = Math.max(drawnRight, shadowRight + shadow.dx + blur);
            drawnBottom = Math.max(drawnBottom, shadowBottom + shadow.dy + blur);
        }
        if (clipped) {
            drawnLeft = Math.max(drawnLeft, x);
            drawnTop = Math.max(drawnTop, y);
            drawnRight = Math.min(drawnRight, x + textW);
            drawnBottom = Math.min(drawnBottom, y + textH);
            // Decorations of whole shown lines draw unclipped below the cut,
            // with their shadow room.
            if (decoBelow) {
                float reach = decoBottom;
                if (shadow != null) {
                    float blur = 2 * Math.max(shadow.radius, 0) + 1;
                    reach = Math.max(reach, decoBottom + shadow.dy + blur);
                }
                drawnBottom = Math.max(drawnBottom, reach);
            }
        }
        if (drawnRight > drawnLeft && drawnBottom > drawnTop) {
            left = Math.min(left, drawnLeft);
            top = Math.min(top, drawnTop);
            right = Math.max(right, drawnRight);
            bottom = Math.max(bottom, drawnBottom);
        }
        out.set((float) Math.floor(left), (float) Math.floor(top), (float) Math.ceil(right), (float) Math.ceil(bottom));
    }

    /** Half the vertical extent of decoration d around its center, with AA margin. */
    private static float decorationVerticalPad(Text.Decoration d) {
        float t = d.thickness;
        switch (d.style) {
            case Protocol.DECORATION_DOUBLE:
                return 1.5f * t + 1;
            case Protocol.DECORATION_WAVY:
                return Math.max(t, 1) + t / 2 + 1;
            default:
                return t / 2 + 1;
        }
    }

    /** Clips to the lines shown when they are cut: at shownHeight. */
    private void clipShown(Canvas canvas, float shownHeight) {
        canvas.clipRect(0, 0, layout.getWidth(), shownHeight);
    }

    /**
     * Draws the decorations a paint cannot, in their styles and colors: a
     * line on each line a span reaches, under or through its characters.
     * When the lines are cut, only those shown draw: a whole line's
     * unclipped, so an underline below the descenders of the last one stays
     * whole; a line the box cuts through clipped as its glyphs are.
     */
    private void drawDecorations(Canvas canvas, boolean cut, float shownHeight) {
        CharSequence text = layout.getText();
        if (!(text instanceof Spanned)) return;
        Spanned spanned = (Spanned) text;
        int lines = layout.getLineCount();
        if (shadow != null) {
            linePaint.setShadowLayer(Math.max(0.01f, shadow.radius), shadow.dx, shadow.dy, shadow.color);
        } else {
            linePaint.clearShadowLayer();
        }
        for (Text.Decoration d : spanned.getSpans(0, text.length(), Text.Decoration.class)) {
            int start = spanned.getSpanStart(d), end = spanned.getSpanEnd(d);
            linePaint.setColor(d.color);
            for (int line = layout.getLineForOffset(start); line < lines; line++) {
                int lineStart = layout.getLineStart(line), lineEnd = layout.getLineEnd(line);
                if (lineStart >= end) break;
                if (cut && layout.getLineTop(line) >= shownHeight) break;
                boolean through = cut && layout.getLineBottom(line) > shownHeight + 1;
                int a = Math.max(start, lineStart), b = Math.min(end, lineEnd);
                if (layout.getEllipsisCount(line) > 0) b = Math.min(b, lineStart + layout.getEllipsisStart(line));
                if (a >= b) continue;
                float x1 = layout.getPrimaryHorizontal(a);
                float x2 = b < lineEnd ? layout.getPrimaryHorizontal(b) : layout.getLineRight(line);
                if (layout.getParagraphDirection(line) < 0 && b >= lineEnd) x2 = layout.getLineLeft(line);
                float baseline = layout.getLineBaseline(line) - d.shift;
                if (through) {
                    canvas.save();
                    clipShown(canvas, shownHeight);
                }
                if (d.underline) {
                    float under = d.autoUnder ? underlineBelow(spanned, a, b, d) : d.under;
                    drawLine(canvas, d, Math.min(x1, x2), Math.max(x1, x2), baseline + under);
                }
                if (d.strike) drawLine(canvas, d, Math.min(x1, x2), Math.max(x1, x2), baseline + d.through);
                if (through) canvas.restore();
            }
        }
    }

    /** The paint {@link #underlineBelow} measures with, apart from the layout's, which it leaves alone. */
    private static final TextPaint DESCENDER_PAINT = new TextPaint();
    private static final Rect DESCENDER_BOUNDS = new Rect();
    /** How far the ink of {@code g j p q y} reaches below the baseline, by typeface, size and style. */
    private static final HashMap<DescenderKey, Float> DESCENDERS = new HashMap<>();

    /** What the descender of {@link #underlineBelow} depends on: the run's typeface, size, synthetic bold or slant, variations and features. */
    private static final class DescenderKey {
        final Typeface typeface;
        final float size, skew;
        final boolean bold;
        final String variation, features;

        DescenderKey(TextPaint p) {
            typeface = p.getTypeface();
            size = p.getTextSize();
            skew = p.getTextSkewX();
            bold = p.isFakeBoldText();
            variation = p.getFontVariationSettings();
            features = p.getFontFeatureSettings();
        }

        @Override
        public boolean equals(Object o) {
            if (!(o instanceof DescenderKey)) return false;
            DescenderKey k = (DescenderKey) o;
            return typeface == k.typeface && size == k.size && skew == k.skew && bold == k.bold
                    && Objects.equals(variation, k.variation) && Objects.equals(features, k.features);
        }

        @Override
        public int hashCode() {
            int h = System.identityHashCode(typeface) * 31 + Float.floatToIntBits(size);
            h = h * 31 + Float.floatToIntBits(skew) + (bold ? 1 : 0);
            return h * 31 + Objects.hashCode(variation) * 7 + Objects.hashCode(features);
        }
    }

    /**
     * How far below the baseline the center of a solid underline of d's thickness goes under
     * [{@code a}, {@code b}) of {@code spanned}: its usual place, moved below the ink of
     * {@code g j p q y} in the run's own fonts (their metric spans applied; the deepest, when
     * the run changes font), with a gap of the thickness, at least a point, as
     * {@code driver.UnderlineTop} places it.
     */
    private float underlineBelow(Spanned spanned, int a, int b, Text.Decoration d) {
        float descender = 0;
        for (int at = a; at < b; ) {
            int next = spanned.nextSpanTransition(at, b, MetricAffectingSpan.class);
            TextPaint tp = DESCENDER_PAINT;
            tp.set(layout.getPaint());
            for (MetricAffectingSpan span : spanned.getSpans(at, next, MetricAffectingSpan.class)) {
                span.updateMeasureState(tp);
            }
            tp.setTextSize(d.sizePx);
            descender = Math.max(descender, descender(tp));
            at = next;
        }
        if (descender <= 0) return d.under;
        float extra = d.style == Protocol.DECORATION_WAVY || d.style == Protocol.DECORATION_DOUBLE ? d.thickness : 0;
        return Math.max(d.under, descender + 1.5f * d.thickness + extra);
    }

    /** How far the ink of {@code g j p q y} in {@code tp}'s font reaches below the baseline: measured once per font. */
    private static float descender(TextPaint tp) {
        DescenderKey key = new DescenderKey(tp);
        Float descender = DESCENDERS.get(key);
        if (descender == null) {
            if (DESCENDERS.size() >= 64) DESCENDERS.clear();
            tp.getTextBounds("gjpqy", 0, 5, DESCENDER_BOUNDS);
            descender = (float) DESCENDER_BOUNDS.bottom;
            DESCENDERS.put(key, descender);
        }
        return descender;
    }

    /** Draws one decoration line from x1 to x2 centered on y, in d's style. */
    private void drawLine(Canvas canvas, Text.Decoration d, float x1, float x2, float y) {
        float t = d.thickness;
        linePaint.setPathEffect(null);
        switch (d.style) {
            case Protocol.DECORATION_DOUBLE:
                linePaint.setStyle(Paint.Style.FILL);
                canvas.drawRect(x1, y - 1.5f * t, x2, y - 0.5f * t, linePaint);
                canvas.drawRect(x1, y + 0.5f * t, x2, y + 1.5f * t, linePaint);
                break;
            case Protocol.DECORATION_DOTTED:
            case Protocol.DECORATION_DASHED: {
                boolean dotted = d.style == Protocol.DECORATION_DOTTED;
                linePaint.setStyle(Paint.Style.STROKE);
                linePaint.setStrokeWidth(t);
                if (dotted) {
                    linePaint.setPathEffect(new DashPathEffect(new float[] {t, t}, 0));
                } else if (x2 - x1 > 6 * t) {
                    // Match driver.DecorationDashes, ending each line on a whole dash.
                    float width = x2 - x1, dash = 3 * t, gap = 2 * t;
                    int n = (int) ((width + gap) / (dash + gap));
                    float wide = n > 1 ? (width - n * dash) / (n - 1) : Float.POSITIVE_INFINITY;
                    float narrow = (width - (n + 1) * dash) / n;
                    float spacing = narrow <= 0 || Math.abs(wide - gap) < Math.abs(narrow - gap) ? wide : narrow;
                    linePaint.setPathEffect(new DashPathEffect(new float[] {dash, spacing}, 0));
                } else {
                    linePaint.setPathEffect(null);
                }
                canvas.drawLine(x1, y, x2, y, linePaint);
                break;
            }
            case Protocol.DECORATION_WAVY: {
                float amp = Math.max(t, 1), step = 2 * amp;
                wave.rewind();
                wave.moveTo(x1, y);
                boolean up = true;
                for (float x = x1; x < x2; x += step) {
                    wave.quadTo(x + step / 2, y + (up ? -2 : 2) * amp, Math.min(x + step, x2), y);
                    up = !up;
                }
                linePaint.setStyle(Paint.Style.STROKE);
                linePaint.setStrokeWidth(t);
                canvas.drawPath(wave, linePaint);
                break;
            }
            default:
                linePaint.setStyle(Paint.Style.FILL);
                canvas.drawRect(x1, y - t / 2, x2, y + t / 2, linePaint);
        }
    }

    /**
     * Fills the spans' backgrounds: a box on each line a span reaches, around its visible characters (trailing spaces left out), within its font's ascent and descent, rounded at most to half its painted height.
     */
    private void drawBackgrounds(Canvas canvas) {
        CharSequence text = layout.getText();
        if (!(text instanceof Spanned)) return;
        Spanned spanned = (Spanned) text;
        Text.Background[] backgrounds = spanned.getSpans(0, text.length(), Text.Background.class);
        int lines = layout.getLineCount();
        for (Text.Background bg : backgrounds) {
            int start = spanned.getSpanStart(bg), end = spanned.getSpanEnd(bg);
            backgroundPaint.setColor(bg.color);
            for (int line = layout.getLineForOffset(start); line < lines; line++) {
                int lineStart = layout.getLineStart(line), lineEnd = layout.getLineVisibleEnd(line);
                if (lineStart >= end) break;
                int a = Math.max(start, lineStart), b = Math.min(end, lineEnd);
                if (a >= b) continue;
                float x1 = layout.getPrimaryHorizontal(a);
                float x2 = b < layout.getLineEnd(line) ? layout.getPrimaryHorizontal(b) : layout.getLineRight(line);
                if (layout.getParagraphDirection(line) < 0 && b >= lineEnd) x2 = layout.getLineLeft(line);
                float baseline = layout.getLineBaseline(line);
                backgroundRect.set(Math.min(x1, x2), baseline + bg.top, Math.max(x1, x2), baseline + bg.bottom);
                canvas.drawRoundRect(backgroundRect, bg.radius, bg.radius, backgroundPaint);
            }
        }
    }
}
