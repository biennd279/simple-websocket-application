package main

import (
	"flag"
	"log"
	"net/http"
	"strings"
	"text/template"

	"github.com/gorilla/websocket"
)

var addr = flag.String("addr", ":8080", "http service address")

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
}

// getWebSocketScheme returns "wss" when the incoming request is HTTPS, and "ws" otherwise.
// It checks direct TLS as well as common reverse-proxy headers.
func getWebSocketScheme(r *http.Request) string {
	// Direct TLS
	if r.TLS != nil {
		return "wss"
	}
	// RFC 7239 Forwarded header: e.g., "proto=https; host=example.com"
	if fwd := r.Header.Get("Forwarded"); fwd != "" {
		// Simple/robust check without full parsing
		if strings.Contains(strings.ToLower(fwd), "proto=https") {
			return "wss"
		}
	}
	// Common non-standard proxy headers
	if xfProto := strings.ToLower(r.Header.Get("X-Forwarded-Proto")); xfProto != "" {
		// Can be comma-separated list; check if any value is https
		for _, p := range strings.Split(xfProto, ",") {
			if strings.TrimSpace(p) == "https" {
				return "wss"
			}
		}
	}
	if strings.ToLower(r.Header.Get("X-Forwarded-Ssl")) == "on" {
		return "wss"
	}
	if strings.ToLower(r.Header.Get("X-Forwarded-Scheme")) == "https" {
		return "wss"
	}
	return "ws"
}

func home(w http.ResponseWriter, r *http.Request) {
	scheme := getWebSocketScheme(r)
	homeTemplate.Execute(w, scheme+"://"+r.Host+"/echo")
}

func echo(w http.ResponseWriter, r *http.Request) {
	c, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Print("upgrade:", err)
		return
	}
	defer c.Close()
	for {
		mt, message, err := c.ReadMessage()
		if err != nil {
			log.Println("read:", err)
			break
		}
		log.Printf("recv: %s", message)
		err = c.WriteMessage(mt, message)
		if err != nil {
			log.Println("write:", err)
			break
		}
	}
}

func main() {
	flag.Parse()
	log.SetFlags(0)

	http.HandleFunc("/echo", echo)
	http.HandleFunc("/", home)

	log.Println("Listening on", *addr)

	log.Fatal(http.ListenAndServe(*addr, nil))
}

var homeTemplate = template.Must(template.New("").Parse(`
<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<script>  
window.addEventListener("load", function(evt) {

    var output = document.getElementById("output");
    var input = document.getElementById("input");
    var ws;

    var print = function(message) {
        var d = document.createElement("div");
        d.textContent = message;
        output.appendChild(d);
        output.scroll(0, output.scrollHeight);
    };

    document.getElementById("open").onclick = function(evt) {
        if (ws) {
            return false;
        }
        ws = new WebSocket("{{.}}");
        ws.onopen = function(evt) {
            print("OPEN");
        }
        ws.onclose = function(evt) {
            print("CLOSE");
            ws = null;
        }
        ws.onmessage = function(evt) {
            print("RESPONSE: " + evt.data);
        }
        ws.onerror = function(evt) {
            print("ERROR: " + evt.data);
        }
        return false;
    };

    document.getElementById("send").onclick = function(evt) {
        if (!ws) {
            return false;
        }
        print("SEND: " + input.value);
        ws.send(input.value);
        return false;
    };

    document.getElementById("close").onclick = function(evt) {
        if (!ws) {
            return false;
        }
        ws.close();
        return false;
    };

});
</script>
</head>
<body>
<table>
<tr><td valign="top" width="50%">
<p>Click "Open" to create a connection to the server, 
"Send" to send a message to the server and "Close" to close the connection. 
You can change the message and send multiple times.
<p>
<form>
<button id="open">Open</button>
<button id="close">Close</button>
<p><input id="input" type="text" value="Hello world!">
<button id="send">Send</button>
</form>
</td><td valign="top" width="50%">
<div id="output" style="max-height: 70vh;overflow-y: scroll;"></div>
</td></tr></table>
</body>
</html>
`))
