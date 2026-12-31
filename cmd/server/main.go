package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"

	"github.com/babyname/fate/v4"
	"github.com/babyname/fate/v4/config"
	"github.com/babyname/fate/v4/internal/database"
	fatehttp "github.com/babyname/fate/v4/internal/http"
	"github.com/babyname/fate/v4/resources"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:18080", "listen address")
	noBrowser := flag.Bool("no-browser", false, "do not open the web UI automatically")
	flag.Parse()

	cfg := config.DefaultConfig()
	f, err := fate.New(cfg)
	if err != nil {
		log.Fatal("初始化本地数据失败: ", err)
	}

	inserted, err := database.EnsureSeeded(context.Background(), f.Repo().Client)
	if err != nil {
		log.Fatal("初始化本地字库失败: ", err)
	}
	if inserted > 0 {
		fmt.Printf("首次运行，已初始化本地字库（%d 字）\n", inserted)
	}

	handler := fatehttp.NewHandler(f, resources.StaticSub, f.Repo())
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal("启动本地服务失败: ", err)
	}

	url := "http://" + ln.Addr().String()
	fmt.Printf("FATE 已就绪：%s\n", url)
	fmt.Println("浏览器会自动打开；关闭此窗口或按 Ctrl+C 即可退出。")

	if !*noBrowser {
		go func() {
			if err := database.OpenBrowser(url); err != nil {
				fmt.Printf("自动打开浏览器失败，请手动访问 %s\n", url)
			}
		}()
	}

	if err := (&http.Server{Handler: handler}).Serve(ln); err != nil {
		log.Fatal("服务已停止: ", err)
	}
}
