#include <iostream>
#include <vector>
#include <string>
#include <map>
#include <algorithm>
#include <stdexcept>
#include <thread>
#include <mutex>
#include <atomic>
#include <fstream>
#include <chrono>
struct Noisy { std::string n; Noisy(std::string s) : n(s) {} ~Noisy() { std::cout << "  cleaned " << n << "\n"; } };
int deep(int n) { Noisy x("level " + std::to_string(n)); if (n == 0) throw std::runtime_error("from the bottom"); return deep(n - 1) + 1; }
int main() { std::map<std::string, int> m{{"b", 2}, {"a", 1}}; for (auto &p : m) std::cout << p.first << "=" << p.second << " "; std::cout << std::endl;
 try { deep(2); } catch (const std::exception &e) { std::cout << "caught: " << e.what() << "\n"; } try { std::vector<int> v(3); v.at(10) = 1; } catch (const std::out_of_range &e) { std::cout << "range error caught\n"; }
 std::atomic<int> n{0}; std::mutex mu; long sum = 0; std::vector<std::thread> t; for (int i = 0; i < 4; i++) t.emplace_back([&, i] { for (int k = 0; k < 20000; k++) { n++; if (k % 1000 == 0) { std::lock_guard<std::mutex> g(mu); sum += i; } } }); for (auto &x : t) x.join(); std::cout << "threads: " << n << " " << sum << "\n";
 { std::ofstream f("cpp.txt"); f << "file " << 3.5 << "\n"; } std::ifstream f("cpp.txt"); std::string l; std::getline(f, l); std::cout << l << "\n"; auto a = std::chrono::steady_clock::now(); std::this_thread::sleep_for(std::chrono::milliseconds(50)); auto d = std::chrono::duration_cast<std::chrono::milliseconds>(std::chrono::steady_clock::now() - a).count(); std::cout << (d >= 49 && d < 200 ? "sleep ok" : "sleep wrong") << std::endl; return 0; }
