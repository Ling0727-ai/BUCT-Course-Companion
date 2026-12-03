package main

/*
#include <jni.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>

static jclass school_browser(JNIEnv *env, jobject context) {
	jclass contextType = (*env)->GetObjectClass(env, context);
	jmethodID getLoader = (*env)->GetMethodID(env, contextType, "getClassLoader", "()Ljava/lang/ClassLoader;");
	if (!getLoader) return NULL;
	jobject loader = (*env)->CallObjectMethod(env, context, getLoader);
	if ((*env)->ExceptionCheck(env) || !loader) return NULL;
	jclass loaderType = (*env)->GetObjectClass(env, loader);
	jmethodID load = (*env)->GetMethodID(env, loaderType, "loadClass", "(Ljava/lang/String;)Ljava/lang/Class;");
	if (!load) return NULL;
	jstring name = (*env)->NewStringUTF(env, "io.github.ling0727ai.buctcoursecompanion.SchoolBrowserActivity");
	return name ? (jclass)(*env)->CallObjectMethod(env, loader, load, name) : NULL;
}

static int open_browser(uintptr_t rawEnv, uintptr_t rawContext, const char *address, const char *cookies) {
	JNIEnv *env = (JNIEnv*)rawEnv;
	jobject context = (jobject)rawContext;
	if ((*env)->PushLocalFrame(env, 16) < 0) { (*env)->ExceptionClear(env); return 0; }
	jclass browser = school_browser(env, context);
	if (browser) {
		jmethodID open = (*env)->GetStaticMethodID(env, browser, "open", "(Landroid/content/Context;Ljava/lang/String;Ljava/lang/String;)V");
		if (open) {
			jstring url = (*env)->NewStringUTF(env, address);
			if (url) {
				jstring session = (*env)->NewStringUTF(env, cookies);
				if (session) (*env)->CallStaticVoidMethod(env, browser, open, context, url, session);
			}
		}
	}
	int ok = browser && !(*env)->ExceptionCheck(env);
	if (!ok) (*env)->ExceptionClear(env);
	(*env)->PopLocalFrame(env, NULL);
	return ok;
}

static char *read_browser_session(uintptr_t rawEnv, uintptr_t rawContext, const char *probeURL) {
	JNIEnv *env = (JNIEnv*)rawEnv;
	jobject context = (jobject)rawContext;
	if ((*env)->PushLocalFrame(env, 16) < 0) { (*env)->ExceptionClear(env); return NULL; }
	char *session = NULL;
	jclass browser = school_browser(env, context);
	if (browser) {
		jmethodID read = (*env)->GetStaticMethodID(env, browser, "session", "(Landroid/content/Context;Ljava/lang/String;)Ljava/lang/String;");
		if (read) {
			jstring url = (*env)->NewStringUTF(env, probeURL);
			jstring value = url ? (*env)->CallStaticObjectMethod(env, browser, read, context, url) : NULL;
			if (!(*env)->ExceptionCheck(env) && value) {
				const char *utf = (*env)->GetStringUTFChars(env, value, NULL);
				if (utf) {
					session = strdup(utf);
					(*env)->ReleaseStringUTFChars(env, value, utf);
				}
			}
		}
	}
	if ((*env)->ExceptionCheck(env)) (*env)->ExceptionClear(env);
	(*env)->PopLocalFrame(env, NULL);
	return session;
}

static void clear_browser_session(uintptr_t rawEnv, uintptr_t rawContext) {
	JNIEnv *env = (JNIEnv*)rawEnv;
	if ((*env)->PushLocalFrame(env, 16) < 0) { (*env)->ExceptionClear(env); return; }
	jclass browser = school_browser(env, (jobject)rawContext);
	if (browser) {
		jmethodID clear = (*env)->GetStaticMethodID(env, browser, "clearSession", "()V");
		if (clear) (*env)->CallStaticVoidMethod(env, browser, clear);
	}
	if ((*env)->ExceptionCheck(env)) (*env)->ExceptionClear(env);
	(*env)->PopLocalFrame(env, NULL);
}
*/
import "C"

import (
	"errors"
	"net/http"
	"strings"
	"time"
	"unsafe"

	"buct-course-local/worker/internal/course"
	"fyne.io/fyne/v2/driver"
)

const hasSchoolBrowser = true

func openSchoolBrowser(address string, cookies []course.Cookie) error {
	var session strings.Builder
	for _, cookie := range cookies {
		if cookie.Expires > 0 && cookie.Expires <= time.Now().Unix() {
			continue
		}
		item := http.Cookie{Name: cookie.Name, Value: cookie.Value, Path: cookie.Path, Secure: cookie.Secure, HttpOnly: cookie.HTTPOnly}
		switch cookie.Domain {
		case ".buct.edu.cn", "buct.edu.cn":
			item.Domain = "buct.edu.cn"
		case "course.buct.edu.cn", ".course.buct.edu.cn":
		default:
			continue
		}
		if cookie.Expires > 0 {
			item.Expires = time.Unix(cookie.Expires, 0)
		}
		if value := item.String(); value != "" {
			session.WriteString(value + "\n")
		}
	}
	url, values := C.CString(address), C.CString(session.String())
	defer C.free(unsafe.Pointer(url))
	defer C.free(unsafe.Pointer(values))
	return driver.RunNative(func(raw any) error {
		android, ok := raw.(*driver.AndroidContext)
		if !ok || android.Env == 0 || android.Ctx == 0 || C.open_browser(C.uintptr_t(android.Env), C.uintptr_t(android.Ctx), url, values) == 0 {
			return errors.New("could not start the school browser")
		}
		return nil
	})
}

func readSchoolBrowserSession() (string, string, string) {
	probeURL := C.CString(course.BrowserSessionURL)
	defer C.free(unsafe.Pointer(probeURL))
	var parts []string
	_ = driver.RunNative(func(raw any) error {
		if android, ok := raw.(*driver.AndroidContext); ok && android.Env != 0 && android.Ctx != 0 {
			value := C.read_browser_session(C.uintptr_t(android.Env), C.uintptr_t(android.Ctx), probeURL)
			if value != nil {
				defer C.free(unsafe.Pointer(value))
				parts = strings.SplitN(C.GoString(value), "\n", 3)
			}
		}
		return nil
	})
	if len(parts) != 3 {
		return "", "", ""
	}
	return parts[0], parts[1], parts[2]
}

func clearSchoolBrowserSession() {
	_ = driver.RunNative(func(raw any) error {
		if android, ok := raw.(*driver.AndroidContext); ok && android.Env != 0 && android.Ctx != 0 {
			C.clear_browser_session(C.uintptr_t(android.Env), C.uintptr_t(android.Ctx))
		}
		return nil
	})
}
