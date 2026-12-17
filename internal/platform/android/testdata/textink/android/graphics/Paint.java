package android.graphics;

public class Paint {
    public static final int ANTI_ALIAS_FLAG = 1;
    public static final int FILTER_BITMAP_FLAG = 2;
    public static final int SUBPIXEL_TEXT_FLAG = 0x80;
    public static final int LINEAR_TEXT_FLAG = 0x40;

    private int flags;
    private float textSize = 16;
    private Typeface typeface;
    private boolean fakeBold;
    private String variation, features;

    public int getFlags() { return flags; }
    public void setFlags(int flags) { this.flags = flags; }

    public enum Style {
        FILL, STROKE
    }

    public int color;
    public Style style = Style.FILL;
    public float strokeWidth;
    public PathEffect pathEffect;
    public Xfermode xfermode;
    public boolean hasShadow;
    public float shadowRadius, shadowDx, shadowDy;
    public int shadowColor;

    public Paint() {}

    public Paint(int flags) {}

    public void set(Paint p) {
        flags = p.flags;
        textSize = p.textSize;
        typeface = p.typeface;
        fakeBold = p.fakeBold;
        variation = p.variation;
        features = p.features;
        color = p.color;
        style = p.style;
        strokeWidth = p.strokeWidth;
    }

    public void setTextSize(float size) { textSize = size; }
    public float getTextSize() { return textSize; }
    public void setTypeface(Typeface typeface) { this.typeface = typeface; }
    public Typeface getTypeface() { return typeface; }
    public float getTextSkewX() { return 0; }
    public boolean isFakeBoldText() { return fakeBold; }
    public void setFakeBoldText(boolean bold) { fakeBold = bold; }
    public String getFontVariationSettings() { return variation; }
    public void setFontVariationSettings(String settings) { variation = settings; }
    public String getFontFeatureSettings() { return features; }
    public void setFontFeatureSettings(String settings) { features = settings; }

    public void getTextBounds(String text, int start, int end, Rect bounds) {
        int bottom = Math.round(textSize * 0.2f) * (fakeBold ? 2 : 1);
        bounds.left = 0;
        bounds.top = -bottom * 3;
        bounds.right = (end - start) * Math.round(textSize / 2f);
        bounds.bottom = bottom;
    }

    public void setColor(int color) {
        this.color = color;
    }

    public void setStyle(Style style) {
        this.style = style;
    }

    public void setStrokeWidth(float width) {
        this.strokeWidth = width;
    }

    public void setPathEffect(PathEffect effect) {
        this.pathEffect = effect;
    }

    public void setXfermode(Xfermode xfermode) {
        this.xfermode = xfermode;
    }

    public void setShadowLayer(float radius, float dx, float dy, int shadowColor) {
        this.hasShadow = true;
        this.shadowRadius = radius;
        this.shadowDx = dx;
        this.shadowDy = dy;
        this.shadowColor = shadowColor;
    }

    public void clearShadowLayer() {
        this.hasShadow = false;
        this.shadowRadius = 0;
        this.shadowDx = 0;
        this.shadowDy = 0;
        this.shadowColor = 0;
    }
}
