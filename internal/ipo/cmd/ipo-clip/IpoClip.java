import android.content.ClipData;
import android.os.IBinder;
import android.os.Looper;
import android.os.Process;
import android.util.Base64;
import java.lang.reflect.Method;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Collections;
import java.util.Comparator;
import java.util.List;

public final class IpoClip {
    public static void main(String[] args) {
        if (args.length < 1) {
            System.err.println("missing base64 text");
            System.exit(2);
        }
        try {
            byte[] raw = Base64.decode(args[0], Base64.DEFAULT);
            String text = new String(raw, StandardCharsets.UTF_8);
            if (Looper.getMainLooper() == null) {
                Looper.prepareMainLooper();
            }
            Method getService = Class.forName("android.os.ServiceManager")
                    .getMethod("getService", String.class);
            IBinder binder = (IBinder) getService.invoke(null, "clipboard");
            if (binder == null) {
                System.err.println("clipboard service unavailable");
                System.exit(3);
            }
            Object manager = Class.forName("android.content.IClipboard$Stub")
                    .getMethod("asInterface", IBinder.class)
                    .invoke(null, binder);
            if (manager == null) {
                System.err.println("IClipboard proxy unavailable");
                System.exit(3);
            }
            ClipData clip = ClipData.newPlainText("iridium", text);
            int userId = Process.myUid() / 100000;
            String pkg = "com.android.shell";

            List<Method> candidates = new ArrayList<Method>();
            for (Method m : manager.getClass().getMethods()) {
                if (!"setPrimaryClip".equals(m.getName())) {
                    continue;
                }
                Class<?>[] pts = m.getParameterTypes();
                if (pts.length >= 1 && ClipData.class.isAssignableFrom(pts[0])) {
                    candidates.add(m);
                }
            }
            Collections.sort(candidates, new Comparator<Method>() {
                @Override
                public int compare(Method a, Method b) {
                    return Integer.compare(b.getParameterTypes().length, a.getParameterTypes().length);
                }
            });

            Throwable lastErr = null;
            for (Method m : candidates) {
                Class<?>[] pts = m.getParameterTypes();
                Object[] call = new Object[pts.length];
                call[0] = clip;
                int strIdx = 0;
                int intIdx = 0;
                for (int i = 1; i < pts.length; i++) {
                    Class<?> t = pts[i];
                    if (t == String.class) {
                        call[i] = (strIdx == 0) ? pkg : null;
                        strIdx++;
                    } else if (t == int.class || t == Integer.class) {
                        call[i] = Integer.valueOf(intIdx == 0 ? userId : 0);
                        intIdx++;
                    } else if (t == long.class || t == Long.class) {
                        call[i] = Long.valueOf(0L);
                    } else if (t == boolean.class || t == Boolean.class) {
                        call[i] = Boolean.TRUE;
                    } else {
                        call[i] = null;
                    }
                }
                try {
                    m.invoke(manager, call);
                    System.out.println("IPO_CLIP_OK");
                    return;
                } catch (Throwable err) {
                    lastErr = err;
                }
            }
            if (lastErr != null) {
                lastErr.printStackTrace(System.err);
            } else {
                System.err.println("no compatible setPrimaryClip overload");
            }
            System.exit(4);
        } catch (Throwable t) {
            t.printStackTrace(System.err);
            System.exit(1);
        }
    }
}
