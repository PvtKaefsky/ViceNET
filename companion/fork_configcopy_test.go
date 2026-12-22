package main

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func Test_ENG_8_SettingsSavedWhileRead(t *testing.T) {
	engConfig(t)
	p := plugins[0]
	mux := http.NewServeMux()
	pluginAPI(mux)
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for _, read := range []func(){
		func() { p.val("eng_test") },
		func() {
			c := C()
			for _, st := range c.Plugins {
				for range st.Settings {
				}
			}
		},
	} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					read()
				}
			}
		}()
	}
	for range 100 {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/fw/plugins/"+p.ID, strings.NewReader(`{"settings":{"eng_test":1}}`)))
		if rec.Code != http.StatusOK {
			t.Errorf("save: HTTP %d", rec.Code)
			break
		}
	}
	close(stop)
	wg.Wait()
}

func engFill(v reflect.Value) {
	switch v.Kind() {
	case reflect.Struct:
		for i := range v.NumField() {
			engFill(v.Field(i))
		}
	case reflect.Map:
		v.Set(reflect.MakeMap(v.Type()))
		k, e := reflect.New(v.Type().Key()).Elem(), reflect.New(v.Type().Elem()).Elem()
		engFill(e)
		v.SetMapIndex(k, e)
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		engFill(v.Index(0))
	}
}

func engShared(t *testing.T, path string, a, b reflect.Value) {
	switch a.Kind() {
	case reflect.Struct:
		for i := range a.NumField() {
			engShared(t, path+"."+a.Type().Field(i).Name, a.Field(i), b.Field(i))
		}
	case reflect.Map:
		if a.Pointer() == b.Pointer() {
			t.Errorf("%s is shared", path)
		}
		for _, k := range a.MapKeys() {
			engShared(t, path+"[]", a.MapIndex(k), b.MapIndex(k))
		}
	case reflect.Slice:
		if a.Pointer() == b.Pointer() {
			t.Errorf("%s is shared", path)
		}
		engShared(t, path+"[]", a.Index(0), b.Index(0))
	case reflect.Pointer, reflect.Chan, reflect.Func:
		t.Errorf("%s: a %s this test does not cover", path, a.Kind())
	}
}

func Test_ENG_8_CopySharesNothing(t *testing.T) {
	var src Config
	engFill(reflect.ValueOf(&src).Elem())
	c := cloneConfig(&src)
	if !reflect.DeepEqual(src, c) {
		t.Error("the copy differs")
	}
	engShared(t, "Config", reflect.ValueOf(src), reflect.ValueOf(c))
}
